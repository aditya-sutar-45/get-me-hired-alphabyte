package handlers

import (
	"fmt"
	"io"
	"mime"
	"net/http"
)

const maxMultipartBodyBytes int64 = 10 << 20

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
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return form, nil
		}
		if err != nil {
			return MultipartForm{}, fmt.Errorf("read multipart form: %w", err)
		}

		name := part.FormName()
		filename := part.FileName()
		contentType := part.Header.Get("Content-Type")
		data, readErr := io.ReadAll(part)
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
			form.Fields[name] = string(data)
			continue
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
