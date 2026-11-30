package handlers

import (
	"encoding/json"
	"log"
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
		RespondWithErr(w, http.StatusNotFound, "jobs not found")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseJobsToJobs(jobs))
}

func (h Handler) HandlerCreateJob(w http.ResponseWriter, r *http.Request, user database.User) {
	type Parameters struct {
		CompanyName     string   `json:"company_name"`
		Title           string   `json:"title"`
		Description     string   `json:"description"`
		CustomInterview bool     `json:"custom_interview"`
		Languages       []string `json:"languages"`
	}

	form, err := readMultipartForm(w, r)
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, "failed to parse form")
		return
	}
	params := Parameters{}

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
	jobID := uuid.New()
	kbKey := ""

	if params.CustomInterview {
		kb, ok := form.Files["knowledge_base"]
		if !ok || len(kb.Data) == 0 {
			RespondWithErr(w, http.StatusBadRequest, "invalid file")
			return
		}
		if h.Storage == nil {
			RespondWithErr(w, http.StatusInternalServerError, "object storage is unavailable")
			return
		}
		kbKey = "knowledge-bases/" + jobID.String() + ".pdf"
		contentType := kb.ContentType
		if contentType == "" {
			contentType = "application/pdf"
		}
		if err := h.Storage.Put(r.Context(), kbKey, contentType, kb.Data); err != nil {
			log.Printf("failed to upload knowledge base to R2: %v", err)
			deleteUncommittedObject(h, kbKey)
			RespondWithErr(w, http.StatusInternalServerError, "failed to store knowledge base")
			return
		}
		kbURL, err := h.Storage.PresignGet(r.Context(), kbKey, signedURLLifetime)
		if err != nil {
			log.Printf("failed to sign R2 knowledge base URL: %v", err)
			deleteUncommittedObject(h, kbKey)
			RespondWithErr(w, http.StatusInternalServerError, "something went wrong ingesting")
			return
		}
		err = ingestKnowledgeBase(r.Context(), kbURL, jobID.String())
		if err != nil {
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
		RespondWithErr(w, http.StatusNotFound, "job not found")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseJobToJob(job))
}

func (h Handler) HandlerGetJobsByCompany(w http.ResponseWriter, r *http.Request, user database.User) {
	jobs, err := h.DB.GetJobsByCompany(r.Context(), user.ID)
	if err != nil {
		RespondWithErr(w, http.StatusNotFound, "jobs not found")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseJobsToJobs(jobs))
}

func (h Handler) HandlerDeleteJobByID(w http.ResponseWriter, r *http.Request, u database.User) {
	id := chi.URLParam(r, "id")
	jobID, err := uuid.Parse(id)
	if err != nil {
		RespondWithErr(w, http.StatusInternalServerError, "error parsing uuid")
		return
	}

	job, err := h.DB.GetJobByID(r.Context(), jobID)
	if err != nil {
		RespondWithErr(w, http.StatusNotFound, "job not found")
		return
	}

	if job.CreatedBy != u.ID {
		RespondWithErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	err = h.DB.DeleteJobByID(r.Context(), jobID)
	if err != nil {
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
