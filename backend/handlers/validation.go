package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxJSONRequestBytes int64 = 4 << 20

type createJobParameters struct {
	CompanyName     string   `json:"company_name"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	CustomInterview bool     `json:"custom_interview"`
	Languages       []string `json:"languages"`
}

func decodeJSONRequest(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		return err
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request must contain one JSON value")
		}
		return err
	}
	return nil
}

func validateRegistrationFields(username, email, password string) (string, string, error) {
	username = strings.TrimSpace(username)
	email = strings.TrimSpace(email)
	if err := validateUsername(username); err != nil {
		return "", "", err
	}
	if err := validateEmail(email); err != nil {
		return "", "", err
	}
	if len(password) < 8 || len(password) > 72 {
		return "", "", errors.New("password must be between 8 and 72 bytes")
	}
	return username, email, nil
}

func validateLoginFields(username, password string) (string, error) {
	username = strings.TrimSpace(username)
	if username == "" || utf8.RuneCountInString(username) > 64 || hasControlCharacters(username) {
		return "", errors.New("username is invalid")
	}
	if password == "" || len(password) > 72 {
		return "", errors.New("password is invalid")
	}
	return username, nil
}

func validateUsername(username string) error {
	length := utf8.RuneCountInString(username)
	if length < 3 || length > 64 || hasControlCharacters(username) {
		return errors.New("username must be between 3 and 64 characters")
	}
	return nil
}

func validateEmail(email string) error {
	if len(email) == 0 || len(email) > 254 || strings.ContainsAny(email, "\r\n") {
		return errors.New("email is invalid")
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return errors.New("email is invalid")
	}
	return nil
}

func validateCompanyFields(name, website, description string) (string, string, string, error) {
	name = strings.TrimSpace(name)
	website = strings.TrimSpace(website)
	description = strings.TrimSpace(description)
	if name == "" || utf8.RuneCountInString(name) > 160 {
		return "", "", "", errors.New("company name is required and must be at most 160 characters")
	}
	if utf8.RuneCountInString(description) > 5000 {
		return "", "", "", errors.New("company description must be at most 5000 characters")
	}
	if website != "" {
		parsed, err := url.ParseRequestURI(website)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil {
			return "", "", "", errors.New("company website must be an HTTP or HTTPS URL")
		}
	}
	return name, website, description, nil
}

func validatePDFUpload(file UploadedFile, fieldName string) error {
	if len(file.Data) == 0 {
		return fmt.Errorf("%s file is empty", fieldName)
	}
	if !looksLikePDF(file.Data) {
		return fmt.Errorf("%s must be a PDF file", fieldName)
	}
	return nil
}

func looksLikePDF(data []byte) bool {
	if len(data) < len("%PDF-") {
		return false
	}
	prefixLength := len(data)
	if prefixLength > 1024 {
		prefixLength = 1024
	}
	return bytes.Contains(data[:prefixLength], []byte("%PDF-"))
}

func (p *createJobParameters) validate() error {
	p.CompanyName = strings.TrimSpace(p.CompanyName)
	p.Title = strings.TrimSpace(p.Title)
	p.Description = strings.TrimSpace(p.Description)
	if p.CompanyName == "" || utf8.RuneCountInString(p.CompanyName) > 160 {
		return errors.New("company_name is required and must be at most 160 characters")
	}
	if p.Title == "" || utf8.RuneCountInString(p.Title) > 200 {
		return errors.New("title is required and must be at most 200 characters")
	}
	if p.Description == "" || utf8.RuneCountInString(p.Description) > 20000 {
		return errors.New("description is required and must be at most 20000 characters")
	}
	if len(p.Languages) > 30 {
		return errors.New("languages may contain at most 30 entries")
	}
	for i, language := range p.Languages {
		language = strings.TrimSpace(language)
		if language == "" || utf8.RuneCountInString(language) > 64 {
			return fmt.Errorf("languages[%d] must be between 1 and 64 characters", i)
		}
		p.Languages[i] = language
	}
	if p.Languages == nil {
		p.Languages = []string{}
	}
	return nil
}

func hasControlCharacters(value string) bool {
	for _, character := range value {
		if unicode.IsControl(character) {
			return true
		}
	}
	return false
}
