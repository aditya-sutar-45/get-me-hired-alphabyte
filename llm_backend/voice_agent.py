import json
import logging
import os
from dotenv import load_dotenv
from livekit.agents import (
    JobContext,
    WorkerOptions,
    cli,
    RoomInputOptions,
    RoomOutputOptions,
)
from livekit.agents.voice import AgentSession, Agent
from livekit.plugins import (
    deepgram,
    silero,
    langchain as lk_langchain,
    bey,
)
from llm.livekit_llm import create_workflow

# context_store.last_context will have the context of the last generated question
# context_store.last_question will have the last question for which the context was used for
from llm.context_store import context_store
import asyncio
import aiohttp

load_dotenv()
logger = logging.getLogger("voice-agent")

# LiveKit CLI configures the root handler. Keep SDK internals quiet while preserving warnings/errors.
for noisy_logger_name in (
    "livekit.agents",
    "livekit.plugins",
    "groq",
    "httpx",
    "httpcore",
    "langchain",
    "langgraph",
):
    logging.getLogger(noisy_logger_name).setLevel(logging.WARNING)


# async def send_to_hint_api(question: str, context: str):
#     """Send question and context to the hint generation API"""
#     url = "http://localhost:6969/generate_hint"
#     payload = {
#         "question": question,
#         "context": context
#     }

#     try:
#         async with aiohttp.ClientSession() as session:
#             async with session.post(url, json=payload, timeout=aiohttp.ClientTimeout(total=10)) as response:
#                 if response.status == 200:
#                     result = await response.json()
#                     logger.info(f"✅ Hint API response: {result}")
#                     return result
#                 else:
#                     logger.error(f"❌ Hint API error: {response.status}")
#                     return None
#     except asyncio.TimeoutError:
#         logger.error("❌ Hint API request timeout")
#         return None
#     except Exception as e:
#         logger.error(f"❌ Hint API request failed: {e}")
#         return None


async def send_to_hint_api(question: str, context: str, room):
    """Send question and context to the hint generation API and forward hints to frontend"""
    url = os.getenv("HINT_API_URL")
    if not url and "LIVEKIT_AGENT_DEPLOYMENT" in os.environ:
        if not os.environ["LIVEKIT_AGENT_DEPLOYMENT"]:
            logger.info("Hints disabled: configure HINT_API_URL to enable the remote hint service")
            return None
    url = url or "http://localhost:6969/generate_hint"
    payload = {"question": question, "context": context}

    try:
        async with aiohttp.ClientSession() as session:
            async with session.post(
                url, json=payload, timeout=aiohttp.ClientTimeout(total=10)
            ) as response:
                if response.status == 200:
                    result = await response.json()
                    logger.info("Hint generated successfully")

                    # 🔥 SEND TO FRONTEND VIA LIVEKIT DATA CHANNEL
                    message = {"type": "hint_response", "data": result}

                    await room.local_participant.publish_data(
                        json.dumps(message).encode("utf-8"), reliable=True
                    )

                    logger.info("📡 Hints sent to frontend via data channel")
                    return result

                else:
                    logger.error(f"❌ Hint API error: {response.status}")
                    return None

    except asyncio.TimeoutError:
        logger.error("❌ Hint API request timeout")
        return None
    except Exception as e:
        logger.error(f"❌ Hint API request failed: {e}")
        return None

    

async def print_context_after_question(room):
    last_printed_question = None
    last_sent_pair = None  # Track sent question-context pairs

    while True:
        try:
            question = context_store.last_question
            context = context_store.last_context

            # only proceed if both exist
            if not question or not context:
                await asyncio.sleep(0.25)
                continue

            # normalize question (avoid whitespace dupes)
            normalized_q = question.strip()
            normalized_c = context.strip()

            # Create unique identifier for this pair
            current_pair = (normalized_q, normalized_c)

            # if already printed → skip
            if normalized_q == last_printed_question:
                await asyncio.sleep(0.25)
                continue

            # wait small time to ensure stable (prevents multi-fire)
            await asyncio.sleep(0.4)

            # re-check stable
            if (
                context_store.last_question
                and context_store.last_question.strip() == normalized_q
            ):
                last_printed_question = normalized_q

                logger.info("Interview question: %s", normalized_q)

                # Send to API only if this exact pair hasn't been sent before
                if current_pair != last_sent_pair:
                    logger.info("Generating interview hint")
                    await send_to_hint_api(normalized_q, normalized_c, room)
                    last_sent_pair = current_pair

        except Exception as e:
            logger.error("Question monitoring failed: %s", e)

        await asyncio.sleep(0.25)


async def entrypoint(ctx: JobContext):
    logger.info(f"Starting AI Interview Agent in room: {ctx.room.name}")

    await ctx.connect()
    logger.info(f"Connected to room: {ctx.room.name}")

    participant = await ctx.wait_for_participant()

    # Parse metadata
    job_metadata = {}
    resume = ""
    enable_avatar = True  # Default to True

    if participant.metadata:
        try:
            metadata = json.loads(participant.metadata)
            job_metadata = metadata.get("jobData", {})
            resume = metadata.get("resumeData", "")
            enable_avatar = metadata.get("enableAvatar", True)  # Get from metadata

            logger.info(f"✅ Loaded metadata successfully")
            logger.info(f"   Enable Avatar: {enable_avatar}")
            logger.info(f"   Job: {job_metadata.get('title', 'Unknown')}")
        except json.JSONDecodeError as e:
            logger.warning(f"Failed to parse participant metadata: {e}")
            enable_avatar = True  # Default if parsing fails

    company_name = job_metadata.get("companyName", "Unknown Company")
    job_title = job_metadata.get("title", "Software Developer")
    job_description = job_metadata.get("description", "General technical position")
    languages = job_metadata.get("languages", ["JavaScript", "Python"])
    custom_interview = job_metadata.get("custom_interview", False)
    namespace = job_metadata.get("namespace", None)

    logger.info(f"Interview for: {company_name} - {job_title}")
    logger.info(f"Required languages: {', '.join(languages)}")

    # Create Agent
    agent = Agent(
        instructions=(
            "You are a professional technical interviewer. Follow the interview "
            "workflow and ask one concise question at a time."
        ),
    )

    # Create Agent Session
    session = AgentSession(
        vad=silero.VAD.load(
            min_speech_duration=0.5,
            min_silence_duration=0.8,
            prefix_padding_duration=0.2,
            activation_threshold=0.65,
        ),
        stt=deepgram.STT(
            model="nova-2",
            language="en-IN",
            interim_results=True,
        ),
        llm=lk_langchain.LLMAdapter(
            graph=create_workflow(
                languages=languages,
                job_title=job_title,
                company_name=company_name,
                job_description=job_description,
                resume=resume,
                custom_interview=custom_interview,
                namespace=namespace,
            ),
            stream_mode="custom",
        ),
        tts=deepgram.TTS(
            model="aura-asteria-en",
            encoding="linear16",
            sample_rate=24000,
        ),
        preemptive_generation=True,
        allow_interruptions=True,
        min_interruption_duration=1.0,
        min_interruption_words=2,
        resume_false_interruption=True,
        false_interruption_timeout=1.5,
        min_endpointing_delay=0.8,
        max_endpointing_delay=6.0,
        discard_audio_if_uninterruptible=True,
        user_away_timeout=15.0,
        max_tool_steps=3,
    )

    # CONDITIONALLY start avatar based on metadata
    avatar_session = None

    if enable_avatar:
        try:
            bey_api_key = os.getenv("BEY_API_KEY")
            bey_avatar_id = os.getenv("BEY_AVATAR_ID")

            logger.info(f"🎬 Initializing Beyond Presence avatar")
            logger.info(f"   Avatar ID: {bey_avatar_id}")

            # Create Beyond Presence Avatar Session
            avatar_session = bey.AvatarSession(
                api_key=bey_api_key,
                avatar_id=bey_avatar_id,
                avatar_participant_name="AI-Interviewer-Avatar",
            )

            # Start the avatar first
            await avatar_session.start(session, room=ctx.room)
            logger.info("✅ Beyond Presence avatar started and joined the room")

        except Exception as e:
            logger.error(f"❌ Failed to start avatar: {e}")
            logger.error(f"   Continuing without avatar...")
            avatar_session = None
            enable_avatar = False
    else:
        logger.info("⏭️  Skipping avatar initialization (disabled by user)")

    # Start agent session
    # Disable audio OUTPUT if avatar is handling it
    await session.start(
        room=ctx.room,
        agent=agent,
        room_input_options=RoomInputOptions(
            text_enabled=True,
            audio_enabled=True,  # Always listen to user
        ),
        room_output_options=RoomOutputOptions(
            # Only disable audio if avatar is successfully running
            audio_enabled=(not enable_avatar or avatar_session is None),
        ),
    )

    # Start the context monitoring task
    asyncio.create_task(print_context_after_question(ctx.room))

    logger.info(f"✅ AI Interview Agent started successfully")
    logger.info(f"   Avatar active: {avatar_session is not None}")
    logger.info(f"   Audio output: {not enable_avatar or avatar_session is None}")

    # Initial greeting
    greeting = (
        f"Welcome to your interview for the {job_title} role at {company_name}. "
        f"I've gone through your resume and noticed your background in {', '.join(languages[:2])}. "
        f"Let's start with a quick introduction — could you tell me a bit about yourself and your professional journey?"
    )

    await session.say(greeting, allow_interruptions=True)
    logger.info("✅ Initial greeting sent")


if __name__ == "__main__":
    cli.run_app(
        WorkerOptions(
            entrypoint_fnc=entrypoint,
            num_idle_processes=1,
        )
    )