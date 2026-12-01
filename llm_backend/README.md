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

Set `APP_ENV=production` and `CORS_ALLOWED_ORIGINS` to the exact HTTPS origin of the deployed frontend in this service's environment. The existing frontend origin documented for this project is `https://main.d1sf31qh44ftsn.amplifyapp.com`; replace it if the frontend is now hosted elsewhere. If there are multiple deployed frontends, list their origins comma-separated, without trailing slashes or paths. For local use, `CORS_ALLOWED_ORIGINS` can include `http://localhost:5173`. Set `LLM_PORT` if the service should listen on a port other than 5000. Set the frontend's `VITE_LLM_API_BASE_URL` to this service's public HTTPS base URL and the Go API's `LLM_SERVER_URL` to the same URL. The Go API at `https://get-me-hired-alphabyte.onrender.com` is a separate service. The service validates request sizes and payload shapes; HTTP access logs include request IDs, route, status, and duration, and never include request bodies.

For production, install the requirements and run behind Gunicorn (the Flask development server is for local use only):

```bash
gunicorn --bind "0.0.0.0:${LLM_PORT:-5000}" --workers 2 --timeout 180 --access-logfile - token_server:app
```

Keep this terminal running.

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
