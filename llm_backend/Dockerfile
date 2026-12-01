# Python 3.12 matches the project's local setup. Debian slim uses glibc, required by LiveKit.
FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1

WORKDIR /app

COPY requirements-agent.txt ./
RUN pip install --no-cache-dir -r requirements-agent.txt

RUN useradd --create-home --uid 10001 --shell /usr/sbin/nologin agent
COPY --chown=agent:agent voice_agent.py ./
COPY --chown=agent:agent llm ./llm

USER agent

# LiveKit Cloud runs the worker in production start mode.
CMD ["python", "voice_agent.py", "start"]
