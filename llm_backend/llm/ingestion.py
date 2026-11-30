from glob import glob
from hashlib import sha256
import os
import re
import time
from dotenv import load_dotenv
from langchain_community.document_loaders import TextLoader
from langchain_text_splitters import MarkdownHeaderTextSplitter
from langchain_pinecone import PineconeVectorStore
from llm.embeddings import get_embeddings

load_dotenv()

all_docs = []
headers_to_split = [("##", "question")]
# md_paths = glob("../llm/data/mrkdown/PYTHON.md")


md_paths = glob("../llm/data/mrkdown/*.md")
embeddings = get_embeddings()

BATCH_SIZE = 5
DELAY_SECONDS = 120
MAX_RATE_LIMIT_RETRIES = 3

print("loading markdown files")
for markdown_path in md_paths:
    lang_name = os.path.basename(markdown_path).lower().replace(".md", "")

    loader = TextLoader(markdown_path, encoding="utf-8")
    data = loader.load()
    markdown_content = data[0].page_content

    splitter = MarkdownHeaderTextSplitter(headers_to_split_on=headers_to_split)
    docs = splitter.split_text(markdown_content)

    for i, doc in enumerate(docs):
        doc.metadata["language"] = lang_name
        doc.metadata["source"] = markdown_path  # optional

        # Move question + answer to page_content
        question = doc.metadata.pop("question", None)
        answer = doc.page_content
        doc.page_content = f"Q: {question}\nA: {answer}"

    all_docs.extend(docs)

# batch ingestion
print("markdown files loaded!")
print(f"Total docs: {len(all_docs)}")

def ingest_batch(batch, start):
    end = start + len(batch)
    batch_ids = [
        sha256(
            f"{doc.metadata.get('source', '')}|{doc.page_content}".encode("utf-8")
        ).hexdigest()
        for doc in batch
    ]

    for attempt in range(MAX_RATE_LIMIT_RETRIES + 1):
        try:
            PineconeVectorStore.from_documents(
                batch,
                embeddings,
                ids=batch_ids,
                index_name=os.environ["INDEX_NAME"],
            )
            print(f"Finished documents {start + 1} to {end}.")
            return
        except Exception as error:
            message = str(error)
            is_rate_limit = "RESOURCE_EXHAUSTED" in message or "429" in message
            if not is_rate_limit or attempt == MAX_RATE_LIMIT_RETRIES:
                raise

            retry_match = re.search(r"retry in ([0-9.]+)s", message, re.IGNORECASE)
            server_wait = float(retry_match.group(1)) if retry_match else 0
            wait_seconds = max(DELAY_SECONDS, int(server_wait + 30))
            print(
                f"Rate limit for documents {start + 1}-{end}. "
                f"Waiting {wait_seconds} seconds before retry "
                f"{attempt + 1}/{MAX_RATE_LIMIT_RETRIES}..."
            )
            time.sleep(wait_seconds)


for i in range(0, len(all_docs), BATCH_SIZE):
    batch = all_docs[i : i + BATCH_SIZE]
    end = i + len(batch)
    print(f"Ingesting documents {i + 1} to {end}...")
    ingest_batch(batch, i)

    if end < len(all_docs):
        print(f"Waiting {DELAY_SECONDS} seconds before the next batch...")
        time.sleep(DELAY_SECONDS)

print("Finished ingesting all documents!")
