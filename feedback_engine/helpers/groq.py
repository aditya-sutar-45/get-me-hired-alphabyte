import os

from groq import Groq


def build_hints_prompt(question, context) -> str:
    prompt = f"""
        Interview Question:
        {question}
        Context:
        {context}
    """

    return prompt


def build_user_feedback_prompt(user_answer, question, context) -> str:
    prompt = f"""Reference Context:
{context}

Question:
{question}

Candidate Answer:
{user_answer}
    """
    return prompt


def generate_groq_response(query, system_instruction: str) -> str:
    try:
        client = Groq()

        response = client.chat.completions.create(
            model=os.getenv("GROQ_MODEL", "openai/gpt-oss-20b"),
            temperature=0.1,
            reasoning_format="hidden",
            response_format={"type": "json_object"},
            messages=[
                {"role": "system", "content": system_instruction},
                {"role": "user", "content": query},
            ],
        )

        return response.choices[0].message.content or ""

    except Exception as e:
        print(f"ERROR generating Groq response: {e}")
        return ""
