import logging
import os
import re
from typing import Annotated, List, TypedDict, cast
from dotenv import load_dotenv
from langchain_core.documents import Document
from langchain_groq import ChatGroq
from langchain_pinecone import PineconeVectorStore
from llm.embeddings import get_embeddings
from pinecone import Pinecone
from langgraph.graph import START, StateGraph
from langgraph.config import get_stream_writer
from langgraph.graph.message import add_messages
from langchain_core.messages import BaseMessage, AIMessage, HumanMessage, SystemMessage
from llm.context_store import context_store
from llm.prompts import interview_prompt

load_dotenv()
logger = logging.getLogger("voice-agent")

_required_env = (
    "GROQ_API_KEY",
    "GOOGLE_API_KEY",
    "PINECONE_API_KEY",
    "INDEX_NAME",
    "DEEPGRAM_API_KEY",
)
_missing_env = [name for name in _required_env if not os.getenv(name)]
if _missing_env:
    raise RuntimeError(
        "Missing required voice-agent environment variables: "
        + ", ".join(_missing_env)
    )

# idk
llm = ChatGroq(
    model=os.getenv(
        "GROQ_VOICE_MODEL", os.getenv("GROQ_MODEL", "openai/gpt-oss-20b")
    ),
    temperature=0.1,
    reasoning_format="hidden",
)
embeddings = get_embeddings()
pc = Pinecone(api_key=os.environ["PINECONE_API_KEY"])
index = pc.Index(os.environ["INDEX_NAME"])
vector_store = PineconeVectorStore(embedding=embeddings, index=index)


def _clip_text(text: str, max_chars: int) -> str:
    """Trim text at a word boundary while keeping it readable."""
    text = " ".join(text.split())
    if len(text) <= max_chars:
        return text
    clipped = text[:max_chars].rsplit(" ", 1)[0].rstrip(" ,;:-")
    return clipped + "…"


def _compact_resume(resume: str | None) -> str:
    """Keep only concise, interview-relevant resume sections and omit contact details."""
    if not resume or not resume.strip():
        return "Not provided."

    section_budgets = {
        "summary": 400,
        "skills": 350,
        "experience": 400,
        "projects": 650,
    }
    sections: dict[str, list[str]] = {name: [] for name in section_budgets}
    active_section: str | None = None

    for raw_line in resume.splitlines():
        line = raw_line.strip()
        heading = re.match(r"^(#{1,6})\s+(.+)$", line)
        if heading:
            level = len(heading.group(1))
            title = heading.group(2).strip().lower()
            category = None
            if "summary" in title or "profile" in title:
                category = "summary"
            elif "skill" in title or "technology" in title:
                category = "skills"
            elif "experience" in title or "employment" in title:
                category = "experience"
            elif "project" in title:
                category = "projects"

            if category:
                active_section = category
            elif level <= 2:
                active_section = None
            elif active_section:
                sections[active_section].append(heading.group(2).strip())
            continue

        if not active_section or not line:
            continue
        if re.search(r"[\w.+-]+@[\w.-]+\.[A-Za-z]{2,}", line):
            continue
        if re.search(r"\+?\d[\d .()-]{8,}\d", line):
            continue
        line = re.sub(r"\[([^\]]+)\]\([^)]+\)", r"\1", line)
        line = re.sub(r"https?://\S+", "", line).strip()
        if line:
            sections[active_section].append(line)

    compact_parts = []
    for section, budget in section_budgets.items():
        text = _clip_text(" ".join(sections[section]), budget)
        if text:
            compact_parts.append(f"{section.title()}: {text}")

    if compact_parts:
        return "\n".join(compact_parts)

    # Handle resumes without recognizable Markdown section headings.
    plain_text = re.sub(r"[\w.+-]+@[\w.-]+\.[A-Za-z]{2,}", "", resume)
    plain_text = re.sub(r"\+?\d[\d .()-]{8,}\d", "", plain_text)
    plain_text = re.sub(r"https?://\S+", "", plain_text)
    return _clip_text(plain_text, 1200) or "Not provided."


def _compact_job_requirements(
    job_description: str | None, languages: list[str] | None
) -> str:
    """Select a few technical requirement sentences from a job description."""
    if not job_description or not job_description.strip():
        return "Not provided."

    sentences = [
        sentence.strip()
        for sentence in re.split(r"(?<=[.!?])\s+", " ".join(job_description.split()))
        if sentence.strip()
    ]
    if not sentences:
        return _clip_text(job_description, 900)

    technical_terms = (
        "requir", "experienc", "proficien", "design", "develop", "build",
        "distributed", "scal", "performance", "reliab", "concurr", "goroutine",
        "channel", "rest", "api", "json", "database", "postgres", "mongo",
        "docker", "kubernetes", "microservice", "test", "efficient",
    )
    technical_patterns = [
        re.compile(rf"\b{re.escape(term)}\w*\b") for term in technical_terms
    ]
    language_patterns = [
        re.compile(rf"(?<!\w){re.escape(language.lower())}(?!\w)")
        for language in (languages or [])
        if language
    ]

    def score(sentence: str) -> int:
        lowered = sentence.lower()
        return sum(pattern.search(lowered) is not None for pattern in technical_patterns) + 3 * sum(
            pattern.search(lowered) is not None for pattern in language_patterns
        )

    ranked_indices = sorted(
        range(len(sentences)),
        key=lambda index: (-score(sentences[index]), index),
    )

    selected: list[tuple[int, str]] = []
    selected_chars = 0
    for index in ranked_indices:
        if len(selected) >= 5:
            break
        sentence = sentences[index]
        available_chars = 900 - selected_chars - 2
        if available_chars <= 0:
            continue
        if len(sentence) > available_chars:
            if selected:
                continue
            sentence = _clip_text(sentence, available_chars)
        selected.append((index, sentence))
        selected_chars += len(sentence) + 2
    selected.sort(key=lambda item: item[0])

    return "\n".join(f"- {sentence}" for _, sentence in selected)


class State(TypedDict):
    messages: Annotated[List[BaseMessage], add_messages]
    context: List[Document]
    languages: List[str]
    custom_interview: bool
    namespace: str | None


def retrieve(
    state: State,
    languages: List[str] | None,
    custom_interview: bool | None,
    namespace: str | None,
):
    """Retrieve relevant documents based on the last user message"""
    messages = state.get("messages", [])
    if not messages:
        return {"context": []}

    # some python magic code one line job done clown moment
    query = cast(str, messages[-1].content).strip()

    if not query:
        return {"context": []}

    language_filter = {}
    if languages:
        language_filter["language"] = {"$in": languages}
    if custom_interview:
        language_filter = {}
    if not custom_interview:
        namespace = None

    retrieved_docs = vector_store.similarity_search(
        query=query, k=3, filter=language_filter, namespace=namespace
    )
    return {"context": retrieved_docs}


def generate(state: State, system_message: SystemMessage):
    """Generate interview response based on context and conversation history"""
    messages = state.get("messages", [])

    if not messages:
        greeting = "Hello! I'm ready to start the interview."
        get_stream_writer()({"content": greeting})
        return {"messages": [AIMessage(content=greeting)]}

    MAX_HISTORY = 10
    MAX_STATE_MESSAGES = 50

    # build the full message history: system message + all conversation history

    messages_for_llm: List[BaseMessage] = [system_message, *messages[-MAX_HISTORY:]]
    response = llm.invoke(messages_for_llm)

    usage = getattr(response, "usage_metadata", None) or {}
    legacy_usage = (
        getattr(response, "response_metadata", None) or {}
    ).get("token_usage", {})
    input_tokens = usage.get("input_tokens", legacy_usage.get("prompt_tokens"))
    output_tokens = usage.get("output_tokens", legacy_usage.get("completion_tokens"))
    total_tokens = usage.get("total_tokens", legacy_usage.get("total_tokens"))
    if total_tokens is None and input_tokens is not None and output_tokens is not None:
        total_tokens = input_tokens + output_tokens
    if any(value is not None for value in (input_tokens, output_tokens, total_tokens)):
        logger.info(
            "Groq token usage | input=%s output=%s total=%s",
            input_tokens if input_tokens is not None else "?",
            output_tokens if output_tokens is not None else "?",
            total_tokens if total_tokens is not None else "?",
        )
    else:
        logger.info("Groq token usage unavailable in response metadata")

    question = cast(str, response.content)
    context_store.last_question = question
    get_stream_writer()({"content": question})

    if len(state["messages"]) > MAX_STATE_MESSAGES:
        state["messages"] = state["messages"][-MAX_STATE_MESSAGES:]

    return {"messages": [AIMessage(content=response.content)]}


def create_workflow(
    languages: list[str] | None = None,
    company_name: str | None = None,
    job_title: str | None = None,
    job_description: str | None = None,
    resume: str | None = None,
    custom_interview: bool | None = None,
    namespace: str | None = None,
):
    """Create the LangGraph workflow for the interview agent"""
    resume_context = _compact_resume(resume)
    job_requirements = _compact_job_requirements(job_description, languages)

    def retrieve_with_languages(state: State):
        if languages:
            state["languages"] = languages
        if custom_interview:
            state["custom_interview"] = custom_interview
        if namespace:
            state["namespace"] = namespace
        return retrieve(state, languages, custom_interview, namespace)

    def generate_with_languages(state: State):
        MAX_DOC_CHAR = 1200
        context_docs = state.get("context", [])
        if context_docs:
            docs_content = "\n\n".join(
                doc.page_content[:MAX_DOC_CHAR] for doc in context_docs
            )
        else:
            docs_content = (
                "No specific questions retrieved. Use your general interview knowledge."
            )

        languages_str = ", ".join(cast(List[str], languages))

        job_info = f"""
You are **Candice**, an intelligent and professional AI interviewer representing **{company_name}**.

Candidate resume highlights:
{resume_context}

You are conducting an interview for the position of **{job_title}**.

Key job requirements:
{job_requirements}

The interview focuses on the following languages and technologies:
{languages_str}

You have access to the following relevant context from the company's internal knowledge base:
{docs_content}
        """
        system_message = SystemMessage(
            content=f"""
{job_info}

Use the following interviewer behavior and logic rules:
{interview_prompt}

Remember:
- Do **not** restate the job description or context in your questions.
- Always ask one concise, context-aware question at a time.
- Base your questions on the job requirements, languages, and the candidate’s last response.

Never generate dialogue for the candidate.
Only produce the interviewer’s next question.
Never prefix responses with your name.
"""
        )

        context_store.last_context = docs_content
        # print("LAST CONTEXT FROM LLM: ", context_store.last_context)

        return generate(state=state, system_message=system_message)

    graph_builder = StateGraph(State)

    # Add nodes
    graph_builder.add_node("retrieve", retrieve_with_languages)
    graph_builder.add_node("generate", generate_with_languages)

    # Add edges
    graph_builder.add_edge(START, "retrieve")
    graph_builder.add_edge("retrieve", "generate")

    graph = graph_builder.compile()
    return graph


# i hope ts works bruh
if __name__ == "__main__":
    graph = create_workflow(
        languages=["go", "postgres", "docker"],
        company_name="StreamForge",
        job_title="Backend Engineer (Go)",
        job_description="""
We are looking for a Backend Engineer proficient in Go.
You will design REST APIs, work with PostgreSQL,
build scalable microservices, and deploy using Docker.
Experience with concurrency, context package,
and performance optimization is required.
        """,
        resume="""
# Aditya Sutar

## Skills
- Go (goroutines, channels, context package)
- Node.js, Express
- PostgreSQL, MongoDB
- Docker
- REST API design
- WebSockets

## Projects
### CodeStream
A real-time collaborative code editor built with React and Socket.IO.

### RhyemeSh*t
AI-powered lyrics-to-music generator with backend audio merging using FFmpeg.

## Experience
Built backend services handling real-time communication and database integration.
        """,
        custom_interview=False,
        namespace=None,
    )

    state: State = {
        "messages": [],
        "context": [],
        "languages": ["go"],
        "custom_interview": False,
        "namespace": None,
    }

    while True:
        user_input = input("You: ")
        if user_input == "/q":
            break

        state["messages"].append(HumanMessage(content=user_input))
        response = graph.invoke(state)

        new_message = response["messages"][-1]
        state["messages"].append(new_message)
        state["context"] = response.get("context", state["context"])

        print("Candice:", state["messages"][-1].content)
        print("\n")

    print("\n" + "=" * 50)
    print(f"\nTotal messages in history: {len(state['messages'])}")
