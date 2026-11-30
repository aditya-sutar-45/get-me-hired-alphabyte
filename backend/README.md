# Go Backend Setup Guide

This repository contains the Go backend for the project.
Follow the steps below to set up and run it locally.

---

## Prerequisites

Make sure you have the following installed:

- Go **1.20+**
- Git

Check Go version:

```bash
go version
```

## Get Started

### Clone the Repository

```bash
git clone github.com/aditya-sutar-45/get-me-hired-alphabyte
cd get-me-hired-alphabyte/backend
```

### Setup environment variables

At the root of the backend create a .env file and:

```env
PORT=3000
DB_URL=YOUR_POSTGRESQL_URL
LOCAL_STORE_PATH=path/to/your/local/store
```

### Build and run the backend

```bash
make build
make run
```

The server entry point is `cmd/server`. `make build` writes the binary to `bin/server`; `make run` builds it and starts it.

You can also build and run manually:

```bash
go build -o bin/server ./cmd/server
./bin/server
```
