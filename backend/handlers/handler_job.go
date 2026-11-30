package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/TheSushantKumbhar/get_me_hired/backend/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h Handler) HandlerGetJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := h.DB.GetJobs(r.Context())
	if err != nil {
		slog.Error("failed to load jobs", "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not load jobs")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseJobsToJobs(jobs))
}

func (h Handler) HandlerCreateJob(w http.ResponseWriter, r *http.Request, user database.User) {
	form, err := readMultipartForm(w, r)
	if err != nil {
		slog.Warn("rejected invalid multipart job request", "error", err)
		RespondWithErr(w, http.StatusBadRequest, "failed to parse form")
		return
	}
	params := createJobParameters{}

	jsonStr := form.Fields["params"]
	if jsonStr == "" {
		RespondWithErr(w, http.StatusBadRequest, "missing params")
		return
	}

	err = json.Unmarshal([]byte(jsonStr), &params)
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, "could not decode json")
		return
	}
	if err := params.validate(); err != nil {
		RespondWithErr(w, http.StatusBadRequest, err.Error())
		return
	}
	companyProfile, err := h.DB.GetCompanyProfileByID(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			RespondWithErr(w, http.StatusForbidden, "company profile is required to create jobs")
			return
		}
		slog.Error("company profile lookup before job creation failed", "user_id", user.ID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not load company profile")
		return
	}
	params.CompanyName = companyProfile.CompanyName
	jobID := uuid.New()
	kbKey := ""

	if params.CustomInterview {
		kb, ok := form.Files["knowledge_base"]
		if !ok {
			RespondWithErr(w, http.StatusBadRequest, "knowledge_base PDF is required")
			return
		}
		if err := validatePDFUpload(kb, "knowledge_base"); err != nil {
			RespondWithErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if h.Storage == nil {
			RespondWithErr(w, http.StatusInternalServerError, "object storage is unavailable")
			return
		}
		kbKey = "knowledge-bases/" + jobID.String() + ".pdf"
		if err := h.Storage.Put(r.Context(), kbKey, "application/pdf", kb.Data); err != nil {
			slog.Error("failed to upload knowledge base to R2", "error", err)
			deleteUncommittedObject(h, kbKey)
			RespondWithErr(w, http.StatusInternalServerError, "failed to store knowledge base")
			return
		}
		kbURL, err := h.Storage.PresignGet(r.Context(), kbKey, signedURLLifetime)
		if err != nil {
			slog.Error("failed to sign R2 knowledge base URL", "error", err)
			deleteUncommittedObject(h, kbKey)
			RespondWithErr(w, http.StatusInternalServerError, "something went wrong ingesting")
			return
		}
		err = ingestKnowledgeBase(r.Context(), kbURL, jobID.String())
		if err != nil {
			slog.Error("LLM knowledge-base ingestion failed", "job_id", jobID, "error", err)
			deleteUncommittedObject(h, kbKey)
			RespondWithErr(w, http.StatusInternalServerError, "something went wrong ingesting")
			return
		}
	}

	job, err := h.DB.CreateJob(r.Context(), database.CreateJobParams{
		ID:              jobID,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
		CompanyName:     params.CompanyName,
		Title:           params.Title,
		Description:     params.Description,
		Languages:       params.Languages,
		CustomInterview: params.CustomInterview,
		CreatedBy:       user.ID,
	})
	if err != nil {
		slog.Error("job record creation failed", "job_id", jobID, "error", err)
		if kbKey != "" {
			deleteUncommittedObject(h, kbKey)
		}
		RespondWithErr(w, http.StatusInternalServerError, "could not create job")
		return
	}

	respondWithJSON(w, http.StatusCreated, models.DatabaseJobToJob(job))
}

func (h Handler) HandlerGetJobByID(w http.ResponseWriter, r *http.Request) {
	jobIDStr := chi.URLParam(r, "id")
	jobID, err := uuid.Parse(jobIDStr)
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, "invalid job id")
		return
	}

	job, err := h.DB.GetJobByID(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			RespondWithErr(w, http.StatusNotFound, "job not found")
			return
		}
		slog.Error("job lookup failed", "job_id", jobID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not load job")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseJobToJob(job))
}

func (h Handler) HandlerGetJobsByCompany(w http.ResponseWriter, r *http.Request, user database.User) {
	jobs, err := h.DB.GetJobsByCompany(r.Context(), user.ID)
	if err != nil {
		slog.Error("failed to load company jobs", "user_id", user.ID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not load jobs")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseJobsToJobs(jobs))
}

func (h Handler) HandlerDeleteJobByID(w http.ResponseWriter, r *http.Request, u database.User) {
	id := chi.URLParam(r, "id")
	jobID, err := uuid.Parse(id)
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, "invalid job id")
		return
	}

	job, err := h.DB.GetJobByID(r.Context(), jobID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			RespondWithErr(w, http.StatusNotFound, "job not found")
			return
		}
		slog.Error("job lookup before deletion failed", "job_id", jobID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not load job")
		return
	}

	if job.CreatedBy != u.ID {
		RespondWithErr(w, http.StatusForbidden, "forbidden")
		return
	}

	err = h.DB.DeleteJobByID(r.Context(), jobID)
	if err != nil {
		slog.Error("job deletion failed", "job_id", jobID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "error deleting the job")
		return
	}
	if h.Storage != nil && job.CustomInterview {
		kbKey := "knowledge-bases/" + jobID.String() + ".pdf"
		deleteCommittedObject(h, kbKey)
	}

	type Response struct {
		Message string `json:"message"`
	}

	res := Response{
		Message: "deleted successfully",
	}

	respondWithJSON(w, http.StatusOK, res)
}
