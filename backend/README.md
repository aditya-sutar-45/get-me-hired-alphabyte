# Go Backend

The Go API stores uploaded resumes and custom interview PDFs in a private Cloudflare R2 bucket. Upload bodies are buffered in memory up to 10 MiB; the backend does not save upload files to local disk. The Python service receives short-lived, signed R2 read URLs for processing.

## Runtime configuration

Set these values as environment variables or in a local `.env` file. `.env` is optional and is excluded from the Docker build context.

```env
APP_ENV=development
PORT=3000
DB_URL=postgres://USER:PASSWORD@HOST:5432/DATABASE?sslmode=require
JWT_SECRET=
COOKIE_SECURE=false
COOKIE_SAMESITE=lax

R2_ACCOUNT_ID=your-cloudflare-account-id
R2_BUCKET_NAME=your-private-bucket
R2_ACCESS_KEY_ID=your-r2-access-key-id
R2_SECRET_ACCESS_KEY=your-r2-secret-access-key

LLM_SERVER_URL=http://localhost:5000
CORS_ALLOWED_ORIGINS=http://localhost:5173,https://main.d1sf31qh44ftsn.amplifyapp.com
```

`DB_URL` query parameters are preserved. Set `DB_SSLMODE` and/or `DB_SSLROOTCERT` to override those individual parameters when needed. `CORS_ALLOWED_ORIGINS` accepts a comma-separated list. The defaults are suitable only for local development.

For local development, an unset `JWT_SECRET` is replaced with a random, process-local key, so logins expire when the backend restarts. For the Go API deployment at `https://get-me-hired-alphabyte.onrender.com`, set `APP_ENV=production`, provide a stable random `JWT_SECRET` with at least 32 bytes, and set `COOKIE_SECURE=true`. Use `COOKIE_SAMESITE=none` when the browser frontend and API are on different sites; `none` requires secure cookies and HTTPS. In this configuration, the login cookie is marked `Partitioned`, so browsers can keep it scoped to the frontend site while blocking unpartitioned third-party cookies. Set `CORS_ALLOWED_ORIGINS` to the exact HTTPS origin of the deployed frontend on both the Go API and Python LLM service, plus any other frontend origins, comma-separated and without a trailing slash or path. The existing frontend origin in this example is `https://main.d1sf31qh44ftsn.amplifyapp.com`; update it if the frontend is hosted elsewhere. The frontend's `VITE_API_BASE_URL` can be left unset to use the Render API URL above, or set to `https://get-me-hired-alphabyte.onrender.com/v1`. The API refuses to start in production if these security settings are missing or invalid. Do not use the development defaults in production.

`LLM_SERVER_URL` should be the reachable base URL for the separately hosted Python service. The local default is `http://localhost:5000`; it is required in production so the Go API cannot silently call its own container. This is separate from the Go API's public Render URL.

## Cloudflare R2

Create a private R2 bucket and an R2 API token with object read, write, and delete access for that bucket. Keep the access key and secret in deployment secrets; do not put them in frontend configuration. Configure the four `R2_*` variables above. The Go API uses the account endpoint and the S3-compatible `auto` region.

Resume objects use generated keys under `resumes/`. The existing `resume_path` API/DB field contains that key. Custom interview PDFs use `knowledge-bases/{job-id}.pdf` and are removed when their job is deleted. The bucket should remain private; the Python service reads objects through signed URLs that expire after ten minutes.

## Run locally

```bash
go build -o bin/server ./cmd/server
./bin/server
```

## Build the container

Run this from the `backend` directory:

```bash
docker build -t get-me-hired-backend .
```

Provide the runtime variables through the container platform's secret/configuration settings. The Docker build excludes `.env` and any `store/` contents.
