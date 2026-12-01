# Frontend Setup Guide

This repository contains the frontend for the project.
Follow the steps below to set up and run it locally.

---

## Get Started

### Clone the Repository

```bash
git clone github.com/aditya-sutar-45/get-me-hired-alphabyte
cd get-me-hired-alphabyte/frontend
```

### Install dependencies

```bash
npm install
```

### Run the frontend

```bash
npm run dev
```

The app will run at:
`http://localhost:5173`

## API URLs

When running Vite locally, the app uses these local services by default:

- Go API: `http://localhost:3000/v1`
- Python LLM API: `http://localhost:5000`
- Feedback hint API: `http://localhost:6969`
- Video analysis API: `http://localhost:5001`

Production builds use `https://get-me-hired-alphabyte.onrender.com/v1` for the
Go API by default. You can override it at build time with `VITE_API_BASE_URL`.
The Python services are hosted separately; set these Vite build environment
variables to their public HTTPS base URLs when those features are deployed:

- `VITE_LLM_API_BASE_URL` for room creation, code analysis, knowledge base, and interview feedback.
- `VITE_FEEDBACK_API_BASE_URL` for per-answer feedback hints.
- `VITE_VIDEO_ANALYSIS_API_BASE_URL` for camera analysis.

These `VITE_*` values are embedded in the frontend at build time. The Python
services must also allow the deployed frontend's exact origin in
`CORS_ALLOWED_ORIGINS`. The Go API needs the same frontend origin configured
for its `CORS_ALLOWED_ORIGINS` setting.
