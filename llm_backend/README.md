# Backend Setup Guide

This README explains how to set up and run the backend locally.

## Create .env file in this llm_backend folder

### Visit livekit website signIn/logIn and add this keys

```
LIVEKIT_URL=
LIVEKIT_API_KEY=
LIVEKIT_API_SECRET=
```

### Visit Deepgram  signIn/logIn and add API key

```
DEEPGRAM_API_KEY=
```

### Add Groq API key

```
GROQ_API_KEY=
GROQ_MODEL=openai/gpt-oss-20b
GROQ_VOICE_MODEL=openai/gpt-oss-20b
```

### Visit beyond presence website and add API keys

```
BEY_API_KEY=
BEY_AVATAR_ID=694c83e2-8895-4a98-bd16-56332ca3f449
```

## Create another .env file in llm folder

### Add Groq API key here

```
GROQ_API_KEY=
GROQ_MODEL=openai/gpt-oss-20b
```

### Add Pinecone API keys and index name here

```
INDEX_NAME=
PINECONE_API_KEY=
GOOGLE_API_KEY=
```

## Create Virtual Environment

```bash
uv venv --python 3.13 venv
source venv/bin/activate
```

## Install Dependencies

```bash
pip install -r requirements.txt
```

## Run Token Server

<<<<<<< Updated upstream
Set `APP_ENV=production` and `CORS_ALLOWED_ORIGINS` to the exact HTTPS origin of the deployed frontend in this service's environment. The existing frontend origin documented for this project is `https://main.d1sf31qh44ftsn.amplifyapp.com`; replace it if the frontend is now hosted elsewhere. If there are multiple deployed frontends, list their origins comma-separated, without trailing slashes or paths. For local use, `CORS_ALLOWED_ORIGINS` can include `http://localhost:5173`. Set `LLM_PORT` if the service should listen on a port other than 5000. Set the frontend's `VITE_LLM_API_BASE_URL` to this service's public HTTPS base URL and the Go API's `LLM_SERVER_URL` to the same URL. The Go API at `https://get-me-hired-alphabyte.onrender.com` is a separate service. The service validates request sizes and payload shapes; HTTP access logs include request IDs, route, status, and duration, and never include request bodies.
=======
Set `APP_ENV=production` and `CORS_ALLOWED_ORIGINS` to the exact HTTPS frontend origin(s), comma-separated, in Render. For local use, `CORS_ALLOWED_ORIGINS` can be `http://localhost:5173`. The service validates request sizes and payload shapes; HTTP access logs include request IDs, route, status, and duration, and never include request bodies.
>>>>>>> Stashed changes

For production, install the requirements and run behind Gunicorn (the Flask development server is for local use only):

```bash
gunicorn --bind "0.0.0.0:${LLM_PORT:-5000}" --workers 1 --threads 4 --timeout 180 --access-logfile - --error-logfile - token_server:app
```

Keep this terminal running.

## Build and run the Flask token/API service

The Flask API uses a separate image from the LiveKit worker. From this folder, build it with:

    docker build -f Dockerfile.token-api -t get-me-hired-token-api .

Copy token-api.example.env to a private token-api.env, fill in the keys, and run locally for a production-mode smoke check:

    docker run --rm --env-file token-api.env -p 127.0.0.1:5000:5000 get-me-hired-token-api

For AWS, provide the same variables through the host/container secret settings instead of committing token-api.env. Bind the container to 127.0.0.1:5000 and serve it through an HTTPS reverse proxy; keep inbound port 5000 closed in the EC2 security group. Set TRUSTED_PROXY_HOPS to the number of trusted proxies in front of Flask. The configured frontend origin must be the exact HTTPS origin. The production server requires Groq, Gemini embeddings, Pinecone, and LiveKit credentials before it starts.

The API applies per-IP limits to the model, token, and knowledge-base routes. memory:// keeps limits only inside one process and resets when the process restarts; this image deliberately uses one Gunicorn worker for a small single-instance demo. Configure RATE_LIMIT_STORAGE_URI with shared Redis-compatible storage before using multiple workers or instances. CORS only controls browser access; it is not user authentication. Because these routes can invoke paid provider APIs, put an AWS rate-limiting layer in front of the public service before opening it to broad traffic.

## Deploy Flask token API to Render

The root-level `render.yaml` configures a Render web service for this API. It uses the `llm_backend` folder as the build root, builds `Dockerfile.token-api`, checks `/health`, and binds to Render `PORT`. The Blueprint keeps provider keys out of Git and prompts for them during initial service creation.

1. Push the reviewed code and `render.yaml` to your GitHub branch. Render cannot deploy uncommitted local changes.
2. In Render, create a Blueprint and select the repository and branch containing `render.yaml`. Choose the Free plan.
3. Enter these values when Render prompts for secrets: `GROQ_API_KEY`, `GOOGLE_API_KEY`, `PINECONE_API_KEY`, `INDEX_NAME`, `LIVEKIT_URL`, `LIVEKIT_API_KEY`, and `LIVEKIT_API_SECRET`. Read them from the matching local environment files; never commit them.
4. Wait for the first deploy, then use the generated `https://...onrender.com` URL as the Flask API base URL in the frontend. Render can spin down Free services when idle, so the first request after idle may take longer.

The API uses one Gunicorn worker and in-memory rate limits for this small demo. `PORT` is supplied by Render; do not open port 5000 publicly.

## Run Voice Agent (Development Mode)

Open a new terminal, activate the virtual environment again, then run:

```bash
lk agent dev voice_agent.py
```

## Deploy the voice agent to LiveKit Cloud

The deployment files in this folder build only the LiveKit worker. The Flask token/API server and the feedback hint API are separate services; the frontend still needs public URLs for those services before the full website can work outside your computer.

1. Install the latest LiveKit CLI using the [official CLI instructions](https://docs.livekit.io/reference/developer-tools/livekit-cli/).
2. From this folder, sign in and select the existing LiveKit project:
   
       lk cloud auth
       lk project list
       lk project set-default get-me-hired

   If the project has a different exact name in the CLI list, use that name.
3. Copy agent-secrets.example.env to agent-secrets.env and fill in the provider and Pinecone values. Keep agent-secrets.env private; it is ignored by Git. LiveKit Cloud supplies LIVEKIT_URL, LIVEKIT_API_KEY, and LIVEKIT_API_SECRET to the agent automatically, so do not add those to this file.
4. For hints in the deployed agent, set HINT_API_URL to the reachable URL of the separately hosted feedback service, ending in /generate_hint. Leave it empty to disable hints on LiveKit Cloud. The local fallback is http://localhost:6969/generate_hint.
5. Create and deploy the worker from this folder:

       lk agent create --secrets-file agent-secrets.env --ignore-empty-secrets

   This command creates livekit.toml and deploys the first version. It performs a cloud deployment; review the selected project and secret values before running it.
6. Check the deployment:

       lk agent status
       lk agent logs

For later code updates, run lk agent deploy from this folder. The worker uses the production start command in Dockerfile; local development uses lk agent dev voice_agent.py.
