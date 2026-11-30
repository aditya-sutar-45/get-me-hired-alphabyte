import unittest
from unittest.mock import patch

from llm.ingest_custom import documents_from_pdf
from parsing.resume import get_text_from_resume
from pdf_fetch import fetch_signed_pdf


def make_text_pdf(text: str) -> bytes:
    stream = f"BT /F1 12 Tf 30 90 Td ({text}) Tj ET".encode("ascii")
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] "
        b"/Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
        b"<< /Length "
        + str(len(stream)).encode("ascii")
        + b" >>\nstream\n"
        + stream
        + b"\nendstream",
    ]

    pdf = bytearray(b"%PDF-1.4\n")
    offsets = [0]
    for number, body in enumerate(objects, start=1):
        offsets.append(len(pdf))
        pdf.extend(f"{number} 0 obj\n".encode("ascii"))
        pdf.extend(body)
        pdf.extend(b"\nendobj\n")

    xref_offset = len(pdf)
    pdf.extend(f"xref\n0 {len(offsets)}\n".encode("ascii"))
    pdf.extend(b"0000000000 65535 f \n")
    for offset in offsets[1:]:
        pdf.extend(f"{offset:010d} 00000 n \n".encode("ascii"))
    pdf.extend(
        f"trailer\n<< /Size {len(offsets)} /Root 1 0 R >>\n"
        f"startxref\n{xref_offset}\n%%EOF\n".encode("ascii")
    )
    return bytes(pdf)


class FakeResponse:
    def __init__(self, content: bytes):
        self.content = content

    def __enter__(self):
        return self

    def __exit__(self, *_args):
        return None

    def read(self, size: int) -> bytes:
        return self.content[:size]


class PDFProcessingTests(unittest.TestCase):
    def test_resume_extraction_reads_pdf_bytes_in_memory(self):
        extracted = get_text_from_resume(make_text_pdf("Resume in memory"))
        self.assertIn("Resume in memory", extracted)

    def test_knowledge_base_extraction_returns_in_memory_page_documents(self):
        documents = documents_from_pdf(make_text_pdf("Knowledge base in memory"))
        self.assertEqual(len(documents), 1)
        self.assertIn("Knowledge base in memory", documents[0].page_content)
        self.assertEqual(documents[0].metadata["page"], 0)

    @patch("pdf_fetch.urlopen")
    def test_signed_r2_pdf_fetch_returns_bytes_without_writing_a_file(self, mock_urlopen):
        pdf_data = make_text_pdf("R2 object")
        mock_urlopen.return_value = FakeResponse(pdf_data)
        fetched = fetch_signed_pdf(
            "https://account.r2.cloudflarestorage.com/private/resume.pdf?X-Amz-Signature=short-lived"
        )
        self.assertEqual(fetched, pdf_data)
        mock_urlopen.assert_called_once()

    def test_signed_pdf_fetch_rejects_non_r2_urls(self):
        with self.assertRaises(ValueError):
            fetch_signed_pdf("https://example.com/resume.pdf")


if __name__ == "__main__":
    unittest.main()
