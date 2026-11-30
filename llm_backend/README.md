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

Set `APP_ENV=production` and `CORS_ALLOWED_ORIGINS` to the exact HTTPS frontend origin(s), comma-separated, in AWS. For local use, `CORS_ALLOWED_ORIGINS` can be `http://localhost:5173`. Set `LLM_PORT` if the service should listen on a port other than 5000. The service validates request sizes and payload shapes; HTTP access logs include request IDs, route, status, and duration, and never include request bodies.

For production, install the requirements and run behind Gunicorn (the Flask development server is for local use only):

```bash
gunicorn --bind "0.0.0.0:${LLM_PORT:-5000}" --workers 2 --timeout 180 --access-logfile - token_server:app
```

Keep this terminal running.

## Run Voice Agent (Development Mode)

Open a new terminal, activate the virtual environment again, then run:

```bash
python voice_agent.py dev
```
