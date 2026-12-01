import os
from io import BytesIO

from pypdf import PdfReader
from dotenv import load_dotenv
from groq import Groq

from llm.prompts import resume_system_instructions

if os.getenv("APP_ENV", "development").strip().lower() != "production":
    load_dotenv()


def get_text_from_resume(pdf_data: bytes) -> str:
    try:
        reader = PdfReader(BytesIO(pdf_data))
        full_text = ""

        for i, page in enumerate(reader.pages, start=1):
            try:
                text = page.extract_text()
                if text:
                    full_text += text
                else:
                    print(f"no text found on page {i}")
            except Exception as e:
                print(f"error reading the page {i}", {e})

        return full_text

    except Exception as e:
        print("error getting text from resume: ", e)
        return ""


def parse_resume_from_text(text: str) -> str:
    if not text.strip():
        print("empty text received!")
        return ""

    try:
        client = Groq()
        response = client.chat.completions.create(
            model=os.getenv("GROQ_MODEL", "openai/gpt-oss-20b"),
            temperature=0.1,
            reasoning_format="hidden",
            messages=[
                {"role": "system", "content": resume_system_instructions},
                {"role": "user", "content": text},
            ],
        )
        content = response.choices[0].message.content
        return content.strip() if content else ""

    except Exception as e:
        print("LLM parsing error: ", e)
        return ""
