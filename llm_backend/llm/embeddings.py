from functools import lru_cache
from math import sqrt
import os
from pathlib import Path

from dotenv import load_dotenv
from langchain_core.embeddings import Embeddings
from langchain_google_genai import GoogleGenerativeAIEmbeddings

# Load llm_backend/llm/.env for local runs. AWS environment variables still work.
if os.getenv("APP_ENV", "development").strip().lower() != "production":
    load_dotenv(Path(__file__).resolve().parent / ".env")


class _NormalizedEmbeddings(Embeddings):
    """Normalize reduced-dimensional Gemini embeddings before storing/searching."""

    def __init__(self, embeddings: GoogleGenerativeAIEmbeddings):
        self._embeddings = embeddings

    @staticmethod
    def _normalize(vector: list[float]) -> list[float]:
        magnitude = sqrt(sum(value * value for value in vector))
        if magnitude == 0:
            return vector
        return [value / magnitude for value in vector]

    def embed_documents(self, texts: list[str]) -> list[list[float]]:
        vectors = self._embeddings.embed_documents(texts)
        return [self._normalize(vector) for vector in vectors]

    def embed_query(self, text: str) -> list[float]:
        return self._normalize(self._embeddings.embed_query(text))


@lru_cache(maxsize=1)
def get_embeddings() -> Embeddings:
    return _NormalizedEmbeddings(
        GoogleGenerativeAIEmbeddings(
            model="gemini-embedding-001",
            output_dimensionality=1024,
        )
    )
