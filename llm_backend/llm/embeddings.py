from functools import lru_cache
from pathlib import Path

from dotenv import load_dotenv
from langchain_voyageai import VoyageAIEmbeddings

# Load llm_backend/llm/.env for local runs. AWS environment variables still work.
load_dotenv(Path(__file__).resolve().parent / ".env")


@lru_cache(maxsize=1)
def get_embeddings():
    return VoyageAIEmbeddings(
        model="voyage-4-lite",
        output_dimension=1024,
    )
