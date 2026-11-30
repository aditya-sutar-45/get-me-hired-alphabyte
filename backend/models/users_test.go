package models

import (
	"encoding/json"
	"testing"
)

func TestUserJSONKeepsResumeResponseFields(t *testing.T) {
	encoded, err := json.Marshal(User{
		ResumePath:   "resumes/123.pdf",
		ParsedResume: "parsed resume text",
	})
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatal(err)
	}
	if response["resume_path"] != "resumes/123.pdf" || response["parsed_resume"] != "parsed resume text" {
		t.Fatalf("resume response fields missing or changed: %s", encoded)
	}
}
