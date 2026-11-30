"""Fetch short-lived R2 URLs without writing uploaded documents to disk."""

from urllib.parse import urlparse
from urllib.request import Request, urlopen

MAX_PDF_BYTES = 10 * 1024 * 1024


def fetch_signed_pdf(url: str) -> bytes:
    parsed = urlparse(url)
    if parsed.scheme != "https" or not parsed.hostname or not parsed.hostname.endswith(
        ".r2.cloudflarestorage.com"
    ):
        raise ValueError("PDF URL must be an HTTPS Cloudflare R2 URL")

    try:
        request = Request(url, headers={"Accept": "application/pdf"})
        with urlopen(request, timeout=20) as response:
            data = response.read(MAX_PDF_BYTES + 1)
    except Exception as exc:
        raise ValueError("could not fetch PDF from object storage") from exc

    if len(data) > MAX_PDF_BYTES:
        raise ValueError("PDF exceeds the 10 MiB processing limit")
    if not data:
        raise ValueError("PDF object is empty")
    return data
