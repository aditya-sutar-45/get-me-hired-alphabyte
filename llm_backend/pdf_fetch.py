"""Fetch short-lived R2 URLs without writing uploaded documents to disk."""

from urllib.parse import urlparse
from urllib.request import Request, urlopen

MAX_PDF_BYTES = 10 * 1024 * 1024


class InvalidPDFURL(ValueError):
    pass


class InvalidPDFDocument(ValueError):
    pass


class PDFTooLarge(ValueError):
    pass


class PDFStorageError(RuntimeError):
    pass


def _is_r2_url(url: str) -> bool:
    if not isinstance(url, str) or not url:
        return False
    try:
        parsed = urlparse(url)
        port = parsed.port
    except ValueError:
        return False
    return (
        parsed.scheme == "https"
        and bool(parsed.hostname)
        and parsed.hostname.lower().endswith(".r2.cloudflarestorage.com")
        and port is None
        and parsed.username is None
        and parsed.password is None
        and not parsed.fragment
    )


def fetch_signed_pdf(url: str) -> bytes:
    if not _is_r2_url(url):
        raise InvalidPDFURL("PDF URL must be an HTTPS Cloudflare R2 URL")

    try:
        request = Request(url, headers={"Accept": "application/pdf"})
        with urlopen(request, timeout=20) as response:
            final_url = response.geturl() if hasattr(response, "geturl") else url
            if not _is_r2_url(final_url):
                raise InvalidPDFURL("PDF redirect must remain on Cloudflare R2")
            data = response.read(MAX_PDF_BYTES + 1)
    except Exception as exc:
        if isinstance(exc, InvalidPDFURL):
            raise
        raise PDFStorageError("could not fetch PDF from object storage") from exc

    if len(data) > MAX_PDF_BYTES:
        raise PDFTooLarge("PDF exceeds the 10 MiB processing limit")
    if not data:
        raise InvalidPDFDocument("PDF object is empty")
    if b"%PDF-" not in data[:1024]:
        raise InvalidPDFDocument("object does not contain a PDF signature")
    return data
