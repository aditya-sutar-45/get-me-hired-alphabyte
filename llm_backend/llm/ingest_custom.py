import os
from functools import lru_cache
from io import BytesIO

from langchain_core.documents import Document
from langchain_pinecone import PineconeVectorStore
from langchain_text_splitters import RecursiveCharacterTextSplitter
from pinecone import Pinecone
from pypdf import PdfReader
from llm.embeddings import get_embeddings


def documents_from_pdf(pdf_data: bytes) -> list[Document]:
    reader = PdfReader(BytesIO(pdf_data))
    return [
        Document(page_content=page.extract_text() or "", metadata={"page": page_number})
        for page_number, page in enumerate(reader.pages)
    ]


@lru_cache(maxsize=1)
def _index():
    client = Pinecone(api_key=os.environ["PINECONE_API_KEY"])
    return client.Index(os.environ["INDEX_NAME"])


def ingest_kb(pdf_data: bytes, job_id: str):
    documents = documents_from_pdf(pdf_data)
    if not documents or not any(document.page_content.strip() for document in documents):
        raise ValueError("knowledge base PDF contains no extractable text")

    splitter = RecursiveCharacterTextSplitter(chunk_size=800, chunk_overlap=200)
    chunks = splitter.split_documents(documents=documents)

    PineconeVectorStore.from_documents(
        chunks,
        index_name=os.environ["INDEX_NAME"],
        embedding=get_embeddings(),
        namespace=job_id,
    )

    print(f"ingested {len(chunks)} documents")


def fetch_default_docs(kb_id):
    vector_store = PineconeVectorStore(
        embedding=get_embeddings(), index=_index(), namespace=kb_id
    )
    dim = 1024
    v = [0.0] * dim
    docs = vector_store.similarity_search_by_vector(embedding=v, k=20)
    return [{"content": d.page_content, "metadata": d.metadata} for d in docs]


def search_kb(kb_id, search):
    vector_store = PineconeVectorStore(
        embedding=get_embeddings(), index=_index(), namespace=kb_id
    )
    dim = 1024
    v = [0.0] * dim
    docs = vector_store.similarity_search(query=search, k=20)
    return [{"content": d.page_content, "metadata": d.metadata} for d in docs]
