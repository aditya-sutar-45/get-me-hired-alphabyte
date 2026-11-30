// Package seeds
package seeds

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/api"
	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/google/uuid"
)

func SeedJobs(apiCfg *api.APIConfig) (int, error) {
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		return 0, fmt.Errorf("could not locate jobs seed file")
	}
	data, err := os.Open(filepath.Join(filepath.Dir(sourceFile), "jobs.json"))
	if err != nil {
		return 0, fmt.Errorf("open jobs.json: %w", err)
	}
	defer data.Close()

	type Job struct {
		CompanyName string   `json:"company_name"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Languages   []string `json:"languages"`
	}
	jobs := []Job{}
	decoder := json.NewDecoder(data)
	err = decoder.Decode(&jobs)
	if err != nil {
		return 0, fmt.Errorf("decode jobs.json: %w", err)
	}

	userID, err := uuid.Parse("bbad28c5-aa6d-4f7d-82e1-9a94950bcbe9")
	if err != nil {
		return 0, fmt.Errorf("parse seed user ID: %w", err)
	}

	user, err := apiCfg.DB.GetUserByID(context.Background(), userID)
	if err != nil {
		return 0, fmt.Errorf("get seed user: %w", err)
	}

	existingJobs, err := apiCfg.DB.GetJobsByCompany(context.Background(), user.ID)
	if err != nil {
		return 0, fmt.Errorf("get existing jobs for seed user: %w", err)
	}
	existing := make(map[string]struct{}, len(existingJobs))
	for _, job := range existingJobs {
		existing[jobKey(job.CompanyName, job.Title)] = struct{}{}
	}

	inserted := 0
	for _, job := range jobs {
		key := jobKey(job.CompanyName, job.Title)
		if _, found := existing[key]; found {
			continue
		}
		_, err := apiCfg.DB.CreateJob(context.Background(), database.CreateJobParams{
			ID:          uuid.New(),
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
			CompanyName: job.CompanyName,
			Title:       job.Title,
			Description: job.Description,
			Languages:   job.Languages,
			CreatedBy:   user.ID,
		})
		if err != nil {
			return inserted, fmt.Errorf("insert job %q at %q: %w", job.Title, job.CompanyName, err)
		}
		existing[key] = struct{}{}
		inserted++
	}
	return inserted, nil
}

func jobKey(companyName, title string) string {
	return strings.ToLower(strings.TrimSpace(companyName)) + "\x00" + strings.ToLower(strings.TrimSpace(title))
}
