package handlers

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadMultipartFormPreservesExistingUploadFields(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("role", "user"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("params", `{"custom_interview":true}`); err != nil {
		t.Fatal(err)
	}
	file, err := writer.CreateFormFile("resume", "resume.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, "%PDF-test-content"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/v1/users", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	form, err := readMultipartForm(httptest.NewRecorder(), request)
	if err != nil {
		t.Fatal(err)
	}
	if form.Fields["role"] != "user" || form.Fields["params"] != `{"custom_interview":true}` {
		t.Fatalf("unexpected fields: %#v", form.Fields)
	}
	resume, ok := form.Files["resume"]
	if !ok || resume.Filename != "resume.pdf" || string(resume.Data) != "%PDF-test-content" {
		t.Fatalf("unexpected uploaded file: %#v", resume)
	}
}

func TestReadMultipartFormPreservesCustomInterviewUploadFields(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	params := `{"company_name":"Example","title":"Engineer","custom_interview":true}`
	if err := writer.WriteField("params", params); err != nil {
		t.Fatal(err)
	}
	file, err := writer.CreateFormFile("knowledge_base", "role.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, "%PDF-custom-interview"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/v1/jobs", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	form, err := readMultipartForm(httptest.NewRecorder(), request)
	if err != nil {
		t.Fatal(err)
	}
	if form.Fields["params"] != params {
		t.Fatalf("unexpected job params: %q", form.Fields["params"])
	}
	fileData, ok := form.Files["knowledge_base"]
	if !ok || fileData.Filename != "role.pdf" || string(fileData.Data) != "%PDF-custom-interview" {
		t.Fatalf("unexpected custom interview file: %#v", fileData)
	}
}

func TestReadMultipartFormRejectsBodyOverLimit(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("knowledge_base", "large.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(file, strings.NewReader(strings.Repeat("x", int(maxMultipartBodyBytes)))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/v1/jobs", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	_, err = readMultipartForm(httptest.NewRecorder(), request)
	if err == nil {
		t.Fatal("expected oversized multipart body to be rejected")
	}
}
