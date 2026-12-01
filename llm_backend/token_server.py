import asyncio
import json
import logging
import os
import re
import time
from urllib.parse import urlsplit
from uuid import UUID, uuid4

from dotenv import load_dotenv

# Load local environment files only for local development. In production, the
# process/container must receive secrets from its runtime configuration.
app_env = os.getenv("APP_ENV", "development").strip().lower()
if app_env not in {"development", "test", "production"}:
    raise RuntimeError("APP_ENV must be development, test, or production")
if app_env != "production":
    load_dotenv()
    app_env = os.getenv("APP_ENV", "development").strip().lower()
if app_env not in {"development", "test", "production"}:
    raise RuntimeError("APP_ENV must be development, test, or production")

from flask import Flask, g, jsonify, request
from flask_cors import CORS
from flask_limiter import Limiter
from flask_limiter.util import get_remote_address
from livekit import api
from werkzeug.exceptions import RequestEntityTooLarge
from werkzeug.middleware.proxy_fix import ProxyFix

from groq import Groq
import lizard

from llm.feedback_chain import generate_pairs, get_feedback, retrieve_context
from llm.ingest_custom import fetch_default_docs, ingest_kb, search_kb
from parsing.resume import get_text_from_resume, parse_resume_from_text
from pdf_fetch import fetch_signed_pdf

app = Flask(__name__)
logger = logging.getLogger("avatar-control")

try:
    trusted_proxy_hops = int(os.getenv("TRUSTED_PROXY_HOPS", "0"))
except ValueError as exc:
    raise RuntimeError("TRUSTED_PROXY_HOPS must be a non-negative integer") from exc
if trusted_proxy_hops < 0:
    raise RuntimeError("TRUSTED_PROXY_HOPS must be a non-negative integer")
if trusted_proxy_hops:
    app.wsgi_app = ProxyFix(
        app.wsgi_app,
        x_for=trusted_proxy_hops,
        x_proto=trusted_proxy_hops,
    )

cors_value = os.getenv("CORS_ALLOWED_ORIGINS", "")
if not cors_value and app_env == "production":
    raise RuntimeError("CORS_ALLOWED_ORIGINS is required in production")
cors_origins = [origin.strip() for origin in cors_value.split(",") if origin.strip()]
if not cors_origins:
    cors_origins = ["http://localhost:5173"]
for origin in cors_origins:
    parsed_origin = urlsplit(origin)
    try:
        parsed_origin.port
    except ValueError as exc:
        raise RuntimeError("CORS_ALLOWED_ORIGINS contains an invalid port") from exc
    if (
        parsed_origin.scheme not in {"http", "https"}
        or not parsed_origin.netloc
        or parsed_origin.path
        or parsed_origin.query
        or parsed_origin.fragment
        or parsed_origin.username
        or parsed_origin.password
    ):
        raise RuntimeError("CORS_ALLOWED_ORIGINS must contain exact HTTP(S) origins")
    if app_env == "production" and parsed_origin.scheme != "https":
        raise RuntimeError("production CORS origins must use HTTPS")

if app_env == "production":
    required_production_env = (
        "GROQ_API_KEY",
        "GOOGLE_API_KEY",
        "PINECONE_API_KEY",
        "INDEX_NAME",
        "LIVEKIT_URL",
        "LIVEKIT_API_KEY",
        "LIVEKIT_API_SECRET",
    )
    missing_production_env = [
        name for name in required_production_env if not os.getenv(name)
    ]
    if missing_production_env:
        raise RuntimeError(
            "Missing required production environment variables: "
            + ", ".join(missing_production_env)
        )
    livekit_url = urlsplit(os.environ["LIVEKIT_URL"])
    try:
        livekit_url.port
    except ValueError as exc:
        raise RuntimeError("LIVEKIT_URL is invalid") from exc
    if (
        livekit_url.scheme not in {"wss", "https"}
        or not livekit_url.hostname
        or livekit_url.path
        or livekit_url.query
        or livekit_url.fragment
        or livekit_url.username
        or livekit_url.password
    ):
        raise RuntimeError("LIVEKIT_URL must be a secure LiveKit host URL")

CORS(
    app,
    origins=cors_origins,
    methods=["GET", "POST", "OPTIONS"],
    allow_headers=["Content-Type"],
    max_age=600,
)
app.config["MAX_CONTENT_LENGTH"] = 4 * 1024 * 1024
MAX_CODE_CHARS = 100_000
MAX_TRANSCRIPT_ITEMS = 500
MAX_TRANSCRIPT_TEXT_CHARS = 10_000
SUPPORTED_LANGUAGES = {"python", "java", "javascript", "go"}

logging.basicConfig(level=logging.INFO)
if not cors_value:
    logger.warning("CORS_ALLOWED_ORIGINS is unset; using the localhost development origin")

rate_limit_storage_uri = os.getenv("RATE_LIMIT_STORAGE_URI", "memory://").strip()
if app_env == "production" and rate_limit_storage_uri == "memory://":
    logger.warning(
        "rate limits use per-process memory; keep one worker/instance or configure shared storage"
    )
limiter = Limiter(
    key_func=get_remote_address,
    app=app,
    storage_uri=rate_limit_storage_uri,
    headers_enabled=True,
)


@app.errorhandler(RequestEntityTooLarge)
def request_too_large(_error):
    return jsonify({"error": "request body exceeds the 4 MiB limit"}), 413


@app.errorhandler(429)
def rate_limit_exceeded(error):
    response = jsonify({"error": "too many requests; try again later"})
    response.status_code = 429
    retry_after = error.get_response().headers.get("Retry-After")
    if retry_after:
        response.headers["Retry-After"] = retry_after
    return response


@app.before_request
def start_request_log():
    g.request_id = uuid4().hex
    g.request_started_at = time.monotonic()


@app.after_request
def finish_request_log(response):
    request_id = getattr(g, "request_id", "unknown")
    response.headers["X-Request-ID"] = request_id
    started_at = getattr(g, "request_started_at", time.monotonic())
    route = request.url_rule.rule if request.url_rule else "unmatched"
    logger.info(
        "request completed request_id=%s method=%s route=%s status=%s duration_ms=%.2f",
        request_id,
        request.method,
        route,
        response.status_code,
        (time.monotonic() - started_at) * 1000,
    )
    if app_env == "production":
        response.headers["Cache-Control"] = "no-store"
        response.headers["X-Content-Type-Options"] = "nosniff"
        response.headers["X-Frame-Options"] = "DENY"
        response.headers["Referrer-Policy"] = "no-referrer"
        if request.is_secure:
            response.headers["Strict-Transport-Security"] = "max-age=31536000"
    return response


# Store active avatar sessions
active_avatar_sessions = {}

# @app.route("/create-room", methods=["POST"])
# def create_room_with_metadata():
#     """Generate token with job metadata in participant metadata"""
#     try:
#         data = request.json
#         participant_name = data.get("participant", "user")
#         job_data = data.get("jobData", {})
#         resume_data = data.get("resumeData", "")

#         # Create unique room name
#         room_name = f"interview-{participant_name}-{int(time.time())}"

#         print(f"Creating token for room: {room_name}")
#         print(f"Job data: {job_data}")
#         print(f"Resume: {resume_data}")

#         # Create access token with metadata
#         token = api.AccessToken(
#             api_key=os.getenv("LIVEKIT_API_KEY"),
#             api_secret=os.getenv("LIVEKIT_API_SECRET"),
#         )

#         metadata = {
#             "jobData": job_data,
#             "resumeData": resume_data,
#         }

#         # Add job data as participant metadata
#         token.with_identity(participant_name).with_name(participant_name).with_metadata(
#             json.dumps(metadata)
#         ).with_grants(
#             api.VideoGrants(
#                 room_join=True,
#                 room=room_name,
#                 can_publish=True,
#                 can_subscribe=True,
#             )
#         )

#         jwt_token = token.to_jwt()

#         print(f"Token generated successfully for room: {room_name}")

#         return jsonify(
#             {
#                 "token": jwt_token,
#                 "url": os.getenv("LIVEKIT_URL"),
#                 "room_name": room_name,
#             }
#         )

#     except Exception as e:
#         print(f"Error in create_room_with_metadata: {e}")
#         import traceback

#         traceback.print_exc()
#         return jsonify({"error": str(e)}), 500


@app.route("/create-room", methods=["POST"])
@limiter.limit("10 per minute")
def create_room_with_metadata():
    """Generate token with job metadata in participant metadata"""
    try:
        data = request.get_json(silent=True)
        if not isinstance(data, dict):
            return jsonify({"error": "request body must be a JSON object"}), 400
        participant_name = data.get("participant", "user")
        if not isinstance(participant_name, str) or not re.fullmatch(
            r"[A-Za-z0-9_.-]{1,64}", participant_name
        ):
            return jsonify({"error": "participant must be 1-64 safe characters"}), 400
        job_data = data.get("jobData", {})
        resume_data = data.get("resumeData", "")
        enable_avatar = data.get("enableAvatar", True)
        if not isinstance(job_data, dict):
            return jsonify({"error": "jobData must be an object"}), 400
        if len(json.dumps(job_data, separators=(",", ":"))) > 100_000:
            return jsonify({"error": "jobData must be under 100 KB"}), 400
        if not isinstance(resume_data, str) or len(resume_data) > 100_000:
            return jsonify({"error": "resumeData must be a string under 100 KB"}), 400
        if not isinstance(enable_avatar, bool):
            return jsonify({"error": "enableAvatar must be a boolean"}), 400

        livekit_url = os.getenv("LIVEKIT_URL")
        livekit_api_key = os.getenv("LIVEKIT_API_KEY")
        livekit_api_secret = os.getenv("LIVEKIT_API_SECRET")
        if not all((livekit_url, livekit_api_key, livekit_api_secret)):
            logger.error("LiveKit token service configuration is incomplete")
            return jsonify({"error": "interview token service is unavailable"}), 503
        try:
            parsed_livekit_url = urlsplit(livekit_url)
            parsed_livekit_url.port
        except ValueError:
            return jsonify({"error": "interview token service is unavailable"}), 503
        if (
            parsed_livekit_url.scheme not in {"wss", "https"}
            or not parsed_livekit_url.hostname
            or parsed_livekit_url.path
            or parsed_livekit_url.query
            or parsed_livekit_url.fragment
            or parsed_livekit_url.username
            or parsed_livekit_url.password
        ):
            logger.error("LiveKit token service URL is invalid")
            return jsonify({"error": "interview token service is unavailable"}), 503

        # Create unique room name
        room_name = f"interview-{participant_name}-{uuid4().hex[:12]}"

        # Create access token with metadata
        token = api.AccessToken(
            api_key=livekit_api_key,
            api_secret=livekit_api_secret,
        )

        # ← MODIFIED: Include enableAvatar in metadata
        metadata = {
            "jobData": job_data,
            "resumeData": resume_data,
            "enableAvatar": enable_avatar,
        }

        # Add job data as participant metadata
        token.with_identity(participant_name).with_name(participant_name).with_metadata(
            json.dumps(metadata)
        ).with_grants(
            api.VideoGrants(
                room_join=True,
                room=room_name,
                can_publish=True,
                can_subscribe=True,
            )
        )

        jwt_token = token.to_jwt()

        logger.info("LiveKit interview token created")

        # ← MODIFIED: Include avatar_enabled in response
        return jsonify(
            {
                "token": jwt_token,
                "url": livekit_url,
                "room_name": room_name,
                "avatar_enabled": enable_avatar,
            }
        )

    except Exception:
        logger.exception("LiveKit token creation failed")
        return jsonify({"error": "could not create interview token"}), 500


@app.route("/analyze", methods=["POST"])
@limiter.limit("20 per minute")
def analyze_code():
    """Code analysis endpoint with Lizard + Groq AI"""
    try:
        data = request.get_json(silent=True)
        if not isinstance(data, dict):
            return jsonify({"error": "request body must be a JSON object"}), 400
        code = data.get("code")
        language = data.get("language", "python")
        if not isinstance(code, str) or not code.strip() or len(code) > MAX_CODE_CHARS:
            return jsonify({"error": "code must be a non-empty string under 100 KB"}), 400
        if not isinstance(language, str) or language.lower() not in SUPPORTED_LANGUAGES:
            return jsonify({"error": "language must be python, java, javascript, or go"}), 400
        language = language.lower()

        # Determine file extension based on language
        file_extensions = {
            "python": ".py",
            "java": ".java",
            "javascript": ".js",
            "go": ".go",
        }
        file_ext = file_extensions[language]
        filename = f"temp{file_ext}"

        # Analyze code complexity with Lizard
        analysis = lizard.analyze_file.analyze_source_code(filename, code)

        # Extract complexity metrics
        complexity_metrics = []
        for func in analysis.function_list:
            metrics = {
                "function_name": func.name,
                "cyclomatic_complexity": func.cyclomatic_complexity,
                "lines_of_code": func.nloc,
                "token_count": func.token_count,
                "parameter_count": func.parameter_count,
            }
            complexity_metrics.append(metrics)

        # If no functions detected, provide file-level metrics
        if not complexity_metrics:
            complexity_metrics = [
                {
                    "function_name": "N/A",
                    "cyclomatic_complexity": "No functions detected",
                    "lines_of_code": len(code.splitlines()),
                    "token_count": "N/A",
                    "parameter_count": "N/A",
                }
            ]

        # Format complexity data for Groq prompt
        complexity_summary = "\n".join(
            [
                f"- Function: {m['function_name']}\n"
                f"  Cyclomatic Complexity: {m['cyclomatic_complexity']}\n"
                f"  Lines of Code: {m['lines_of_code']}\n"
                f"  Token Count: {m['token_count']}\n"
                f"  Parameters: {m['parameter_count']}"
                for m in complexity_metrics
            ]
        )

        prompt = f"""
As an expert code reviewer, analyze the following {language} code and provide a concise, point-wise summary with one overall rating at the top.

Code Complexity Metrics (from Lizard):
{complexity_summary}

Code to Review:
{code}

Please respond in the following HTML format:

<h1>Overall Rating (1-10): [rating]</h1>

<h2>Summary:</h2>
<p> [brief description of the code / algorithm] </p>
<ol>
<li><strong>Time Complexity:</strong> [brief analysis]</li>
<li><strong>Space Complexity:</strong> [brief analysis]</li>
<li><strong>Code Quality:</strong> [short notes on readability, maintainability, and best practices]</li>
<li><strong>Optimization Opportunities:</strong> [specific, actionable improvements; include concise before/after if relevant]</li>
<li><strong>Potential Bugs:</strong> [short, clear list of possible issues or edge cases]</li>
<li><strong>Cyclomatic Complexity:</strong> [interpretation of score and whether acceptable]</li>
</ol>

Instructions:
- Keep the response concise, structured, and directly answer the points above.
- Do not include explanations outside the specified fields.
- Use HTML tags exactly as shown for headings and list structure.
"""

        # Call Groq API with enhanced prompt
        client = Groq()
        response = client.chat.completions.create(
            model=os.getenv("GROQ_MODEL", "openai/gpt-oss-20b"),
            reasoning_format="hidden",
            messages=[{"role": "user", "content": prompt}],
        )

        return jsonify(
            {
                "status": "success",
                "complexity_metrics": complexity_metrics,
                "ai_analysis": response.choices[0].message.content or "",
            }
        ), 200

    except Exception:
        logger.exception("code analysis failed")
        return jsonify({"status": "error", "error": "code analysis failed"}), 500


@app.route("/parse", methods=["POST"])
@limiter.limit("10 per minute")
def parse_resume():
    from pdf_fetch import InvalidPDFDocument, InvalidPDFURL, PDFStorageError, PDFTooLarge

    data = request.get_json(silent=True)
    if not isinstance(data, dict):
        return jsonify({"error": "request body must be a JSON object"}), 400
    resume_url = data.get("resume_url")
    if not isinstance(resume_url, str) or not resume_url or len(resume_url) > 4096:
        return jsonify({"error": "resume_url is required"}), 400
    try:
        pdf_data = fetch_signed_pdf(resume_url)
        text = get_text_from_resume(pdf_data=pdf_data)
        if not text:
            return jsonify({"error": "resume contains no extractable text"}), 422

        parsed_resume = parse_resume_from_text(text=text)
        if not parsed_resume:
            logger.error("resume parser returned an empty result")
            return jsonify({"error": "resume parsing failed"}), 502

        return parsed_resume, 200, {"Content-Type": "text/markdown; charset=utf-8"}
    except InvalidPDFURL as exc:
        return jsonify({"error": str(exc)}), 400
    except InvalidPDFDocument as exc:
        return jsonify({"error": str(exc)}), 422
    except PDFTooLarge as exc:
        return jsonify({"error": str(exc)}), 413
    except PDFStorageError:
        logger.error("resume object fetch failed")
        return jsonify({"error": "could not fetch resume from object storage"}), 502
    except Exception:
        logger.exception("resume parsing failed")
        return jsonify({"error": "resume parsing failed"}), 500


@app.route("/ingest_kb", methods=["POST"])
@limiter.limit("10 per minute")
def ingest_knowledge_base():
    from pdf_fetch import InvalidPDFDocument, InvalidPDFURL, PDFStorageError, PDFTooLarge

    data = request.get_json(silent=True)
    if not isinstance(data, dict):
        return jsonify({"error": "request body must be a JSON object"}), 400
    kb_url = data.get("kb_url")
    job_id = data.get("job_id")
    if not isinstance(kb_url, str) or not kb_url or len(kb_url) > 4096:
        return jsonify({"error": "kb_url is required"}), 400
    try:
        job_id = str(UUID(job_id))
    except (ValueError, TypeError, AttributeError):
        return jsonify({"error": "job_id must be a UUID"}), 400
    try:
        pdf_data = fetch_signed_pdf(kb_url)
        ingest_kb(pdf_data, job_id)

        return jsonify({"message": "success"}), 200
    except InvalidPDFURL as exc:
        return jsonify({"error": str(exc)}), 400
    except InvalidPDFDocument as exc:
        return jsonify({"error": str(exc)}), 422
    except PDFTooLarge as exc:
        return jsonify({"error": str(exc)}), 413
    except PDFStorageError:
        logger.error("knowledge-base object fetch failed", extra={"job_id": job_id})
        return jsonify({"error": "could not fetch knowledge base from object storage"}), 502
    except ValueError as exc:
        return jsonify({"error": str(exc)}), 422
    except Exception:
        logger.exception("knowledge-base ingestion failed", extra={"job_id": job_id})
        return jsonify({"error": "knowledge-base ingestion failed"}), 500


@app.route("/kb/<kb_id>", methods=["GET"])
@limiter.limit("60 per minute")
def get_kb(kb_id):
    try:
        kb_id = str(UUID(kb_id))
    except (ValueError, TypeError, AttributeError):
        return jsonify({"error": "knowledge base id must be a UUID"}), 400
    search = request.args.get("search")
    if search is not None and (len(search) > 1000 or not search.strip()):
        return jsonify({"error": "search must contain 1-1000 characters"}), 400

    try:
        if search:
            return search_kb(kb_id, search)
        return fetch_default_docs(kb_id)
    except Exception:
        logger.exception("knowledge-base lookup failed", extra={"job_id": kb_id})
        return jsonify({"error": "knowledge-base lookup failed"}), 500


@app.route("/feedback", methods=["POST"])
@limiter.limit("10 per minute")
def generate_feedback():
    data = request.get_json(silent=True)
    if not isinstance(data, dict) or not isinstance(data.get("transcript"), list):
        return jsonify({"error": "transcript must be an array"}), 400
    transcript = data["transcript"]
    if not transcript or len(transcript) > MAX_TRANSCRIPT_ITEMS:
        return jsonify({"error": "transcript must contain 1-500 items"}), 400
    for index, item in enumerate(transcript):
        if not isinstance(item, dict) or not isinstance(item.get("text"), str):
            return jsonify({"error": f"transcript[{index}] must contain text"}), 400
        if len(item["text"]) > MAX_TRANSCRIPT_TEXT_CHARS:
            return jsonify({"error": f"transcript[{index}].text is too long"}), 400
        speaker = item.get("speaker", "Unknown")
        if not isinstance(speaker, str) or len(speaker) > 128:
            return jsonify({"error": f"transcript[{index}].speaker is invalid"}), 400

    cleaned_transcript = [
        {
            "speaker": item.get("speaker", "Unknown"),
            "text": item["text"].strip(),
        }
        for item in transcript
    ]

    try:
        qa_pairs = generate_pairs(cleaned_transcript=cleaned_transcript)
        context_qa_pairs = retrieve_context(qa_pairs=qa_pairs)
        response = get_feedback(context_qa_pairs=context_qa_pairs)
        return jsonify({"len": len(qa_pairs), "feedback": response}), 200
    except Exception:
        logger.exception("interview feedback generation failed")
        return jsonify({"error": "feedback generation failed"}), 500


@app.route("/health", methods=["GET"])
def health_check():
    """Health check endpoint"""
    return jsonify({"status": "ok", "message": "Backend is running"})


@app.route("/start-avatar", methods=["POST"])
def start_avatar():
    """
    Start avatar session for a room
    This endpoint signals the LiveKit agent to start the avatar
    """
    try:
        data = request.get_json(silent=True)
        if not isinstance(data, dict):
            return jsonify({"error": "request body must be a JSON object"}), 400
        room_name = data.get("room_name")
        if not isinstance(room_name, str) or not re.fullmatch(r"[A-Za-z0-9_.-]{1,128}", room_name):
            return jsonify({"error": "room_name is invalid"}), 400

        if room_name not in active_avatar_sessions:
            return jsonify({"error": "Room not found"}), 404

        session_info = active_avatar_sessions[room_name]

        if session_info["enabled"] and session_info["session_id"]:
            return jsonify(
                {
                    "message": "Avatar already running",
                    "session_id": session_info["session_id"],
                }
            ), 200

        # Generate session ID
        import uuid

        session_id = f"avatar-{uuid.uuid4().hex[:12]}"

        # Update session info
        active_avatar_sessions[room_name]["enabled"] = True
        active_avatar_sessions[room_name]["session_id"] = session_id

        logger.info("avatar session started", extra={"session_id": session_id})

        # Here you would signal the LiveKit agent to start the avatar
        # This could be done via:
        # 1. Publishing a data message to the room
        # 2. Using LiveKit API to send a signal
        # 3. Using a separate message queue/webhook

        # Example using LiveKit API to send data message:
        # (You'll need to implement this based on your agent architecture)
        try:
            # Send signal to agent to start avatar
            asyncio.run(signal_agent_start_avatar(room_name, session_id))
        except Exception:
            logger.exception("could not signal avatar agent to start")

        return jsonify(
            {
                "success": True,
                "session_id": session_id,
                "message": "Avatar session started",
            }
        ), 200

    except Exception:
        logger.exception("avatar session start failed")
        return jsonify({"error": "could not start avatar session"}), 500


@app.route("/stop-avatar", methods=["POST"])
def stop_avatar():
    """
    Stop avatar session for a room
    This completely shuts down the avatar to save tokens
    """
    try:
        data = request.get_json(silent=True)
        if not isinstance(data, dict):
            return jsonify({"error": "request body must be a JSON object"}), 400
        room_name = data.get("room_name")
        session_id = data.get("session_id")
        if not isinstance(room_name, str) or not re.fullmatch(r"[A-Za-z0-9_.-]{1,128}", room_name):
            return jsonify({"error": "room_name is invalid"}), 400
        if session_id is not None and (not isinstance(session_id, str) or len(session_id) > 64):
            return jsonify({"error": "session_id is invalid"}), 400

        if room_name not in active_avatar_sessions:
            return jsonify({"error": "Room not found"}), 404

        session_info = active_avatar_sessions[room_name]

        if not session_info["enabled"]:
            return jsonify({"message": "Avatar already stopped"}), 200

        # Update session info
        active_avatar_sessions[room_name]["enabled"] = False
        active_avatar_sessions[room_name]["session_id"] = None

        logger.info("avatar session stopped", extra={"session_id": session_id})

        # Signal the agent to stop avatar
        try:
            asyncio.run(signal_agent_stop_avatar(room_name, session_id))
        except Exception:
            logger.exception("could not signal avatar agent to stop")

        return jsonify({"success": True, "message": "Avatar session stopped"}), 200

    except Exception:
        logger.exception("avatar session stop failed")
        return jsonify({"error": "could not stop avatar session"}), 500


async def signal_agent_start_avatar(room_name: str, session_id: str):
    """
    Signal the LiveKit agent to start avatar session
    """
    # Implementation depends on your agent architecture
    # Option 1: Use LiveKit Data API to send message to agent
    # Option 2: Use a separate signaling mechanism (Redis, WebSocket, etc.)

    logger.info("signaling avatar agent to start", extra={"session_id": session_id})

    # Example: You could publish a data message to the room
    # that your agent listens for
    try:
        from livekit import api

        lk_api = api.LiveKitAPI(
            url=os.getenv("LIVEKIT_URL"),
            api_key=os.getenv("LIVEKIT_API_KEY"),
            api_secret=os.getenv("LIVEKIT_API_SECRET"),
        )

        # Send data to room (agent should listen for this)
        await lk_api.room.send_data(
            api.SendDataRequest(
                room=room_name,
                data=json.dumps(
                    {
                        "type": "avatar_control",
                        "action": "start",
                        "session_id": session_id,
                    }
                ).encode(),
                topic="avatar_control",
            )
        )

        logger.info("Avatar start signal sent successfully")
    except Exception:
        logger.exception("avatar start signal failed")
        raise


async def signal_agent_stop_avatar(room_name: str, session_id: str):
    """
    Signal the LiveKit agent to stop avatar session
    """
    logger.info("signaling avatar agent to stop", extra={"session_id": session_id})

    try:
        from livekit import api

        lk_api = api.LiveKitAPI(
            url=os.getenv("LIVEKIT_URL"),
            api_key=os.getenv("LIVEKIT_API_KEY"),
            api_secret=os.getenv("LIVEKIT_API_SECRET"),
        )

        # Send data to room
        await lk_api.room.send_data(
            api.SendDataRequest(
                room=room_name,
                data=json.dumps(
                    {
                        "type": "avatar_control",
                        "action": "stop",
                        "session_id": session_id,
                    }
                ).encode(),
                topic="avatar_control",
            )
        )

        logger.info("Avatar stop signal sent successfully")
    except Exception:
        logger.exception("avatar stop signal failed")
        raise


@app.route("/avatar-status/<room_name>", methods=["GET"])
def get_avatar_status(room_name):
    """
    Get current avatar status for a room
    """
    try:
        if not re.fullmatch(r"[A-Za-z0-9_.-]{1,128}", room_name):
            return jsonify({"error": "room_name is invalid"}), 400
        if room_name not in active_avatar_sessions:
            return jsonify({"error": "Room not found"}), 404

        session_info = active_avatar_sessions[room_name]

        return jsonify(
            {
                "room_name": room_name,
                "enabled": session_info["enabled"],
                "session_id": session_info["session_id"],
                "participant": session_info["participant"],
            }
        ), 200

    except Exception:
        logger.exception("avatar status lookup failed")
        return jsonify({"error": "could not load avatar status"}), 500


if __name__ == "__main__":
    try:
        port = int(os.getenv("LLM_PORT", "5000"))
        if not 1 <= port <= 65535:
            raise ValueError
    except ValueError:
        raise SystemExit("LLM_PORT must be an integer between 1 and 65535")
    logger.info("starting LLM API", extra={"port": port})
    app.run(host="0.0.0.0", port=port, debug=False)
