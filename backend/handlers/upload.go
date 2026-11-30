package handlers

import (
	"fmt"
	"io"
	"mime"
	"net/http"
)

const maxMultipartBodyBytes int64 = 10 << 20
const maxMultipartFieldBytes int64 = 64 << 10
const maxMultipartParts = 16

type UploadedFile struct {
	Filename    string
	ContentType string
	Data        []byte
}

type MultipartForm struct {
	Fields map[string]string
	Files  map[string]UploadedFile
}

// readMultipartForm reads uploads only into bounded memory. It intentionally
// avoids ParseMultipartForm, whose memory threshold can spill files to disk.
func readMultipartForm(w http.ResponseWriter, r *http.Request) (MultipartForm, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBodyBytes)
	reader, err := r.MultipartReader()
	if err != nil {
		return MultipartForm{}, fmt.Errorf("invalid multipart form: %w", err)
	}

	form := MultipartForm{
		Fields: make(map[string]string),
		Files:  make(map[string]UploadedFile),
	}
	partCount := 0
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return form, nil
		}
		if err != nil {
			return MultipartForm{}, fmt.Errorf("read multipart form: %w", err)
		}
		partCount++
		if partCount > maxMultipartParts {
			_ = part.Close()
			return MultipartForm{}, fmt.Errorf("multipart form exceeds the %d-part limit", maxMultipartParts)
		}

		name := part.FormName()
		filename := part.FileName()
		contentType := part.Header.Get("Content-Type")
		partLimit := maxMultipartBodyBytes + 1
		if filename == "" {
			partLimit = maxMultipartFieldBytes + 1
		}
		data, readErr := io.ReadAll(io.LimitReader(part, partLimit))
		closeErr := part.Close()
		if readErr != nil {
			return MultipartForm{}, fmt.Errorf("read multipart part: %w", readErr)
		}
		if closeErr != nil {
			return MultipartForm{}, fmt.Errorf("close multipart part: %w", closeErr)
		}

		if name == "" {
			continue
		}
		if filename == "" {
			if int64(len(data)) > maxMultipartFieldBytes {
				return MultipartForm{}, fmt.Errorf("multipart field %q exceeds the %d-byte limit", name, maxMultipartFieldBytes)
			}
			if _, exists := form.Fields[name]; exists {
				return MultipartForm{}, fmt.Errorf("duplicate multipart field %q", name)
			}
			form.Fields[name] = string(data)
			continue
		}
		if int64(len(data)) > maxMultipartBodyBytes {
			return MultipartForm{}, fmt.Errorf("uploaded file exceeds the 10 MiB limit")
		}
		if _, exists := form.Files[name]; exists {
			return MultipartForm{}, fmt.Errorf("duplicate multipart file field %q", name)
		}
		if contentType != "" {
			contentType, _, err = mime.ParseMediaType(contentType)
			if err != nil {
				return MultipartForm{}, fmt.Errorf("invalid file content type: %w", err)
			}
		}
		form.Files[name] = UploadedFile{Filename: filename, ContentType: contentType, Data: data}
	}
}
