package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/TheSushantKumbhar/get_me_hired/backend/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/sqlc-dev/pqtype"
)

func (h Handler) HandlerCreateInterviewSession(w http.ResponseWriter, r *http.Request, user database.User) {
	type Parameters struct {
		JobID uuid.UUID `json:"job_id"`
	}

	params := Parameters{}
	if err := decodeJSONRequest(w, r, &params, 64<<10); err != nil {
		RespondWithErr(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if params.JobID == uuid.Nil {
		RespondWithErr(w, http.StatusBadRequest, "job_id is required")
		return
	}
	if _, err := h.DB.GetJobByID(r.Context(), params.JobID); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("job lookup for interview creation failed", "job_id", params.JobID, "error", err)
		}
		RespondWithErr(w, http.StatusNotFound, "job not found")
		return
	}

	session, err := h.DB.CreateInterviewSession(r.Context(), database.CreateInterviewSessionParams{
		ID:        uuid.New(),
		UserID:    user.ID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		JobID:     params.JobID,
	})
	if err != nil {
		slog.Error("interview session creation failed", "job_id", params.JobID, "user_id", user.ID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not create interview session")
		return
	}

	respondWithJSON(w, http.StatusCreated, models.DatabaseCreateInterviewToCreateInterview(session))
}

func (h Handler) HandlerUpdateInterviewByID(w http.ResponseWriter, r *http.Request, user database.User) {
	type Parameters struct {
		Status        string          `json:"status"`
		Transcript    json.RawMessage `json:"transcript"`
		UserFeedbacks json.RawMessage `json:"user_feedbacks"`
		HintsUsed     json.RawMessage `json:"hints_used"`
	}

	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || sessionID == uuid.Nil {
		RespondWithErr(w, http.StatusBadRequest, "invalid interview session id")
		return
	}

	params := Parameters{}
	if err := decodeJSONRequest(w, r, &params, maxJSONRequestBytes); err != nil {
		RespondWithErr(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	params.Status = strings.TrimSpace(params.Status)
	switch database.InterviewStatus(params.Status) {
	case database.InterviewStatusOngoing, database.InterviewStatusCompleted, database.InterviewStatusIncomplete:
	default:
		RespondWithErr(w, http.StatusBadRequest, "status must be ongoing, completed, or incomplete")
		return
	}

	session, err := h.DB.UpdateInterviewSession(
		r.Context(),
		database.UpdateInterviewSessionParams{
			ID:            sessionID,
			Status:        database.InterviewStatus(params.Status),
			Transcript:    pqtype.NullRawMessage{RawMessage: params.Transcript, Valid: params.Transcript != nil},
			UserFeedbacks: pqtype.NullRawMessage{RawMessage: params.UserFeedbacks, Valid: params.UserFeedbacks != nil},
			HintsUsed:     pqtype.NullRawMessage{RawMessage: params.HintsUsed, Valid: params.HintsUsed != nil},
			UserID:        user.ID,
		},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			RespondWithErr(w, http.StatusNotFound, "interview session not found")
			return
		}
		slog.Error("interview session update failed", "session_id", sessionID, "user_id", user.ID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not update interview session")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseInterviewSessionToInterviewSession(session))
}

func (h Handler) GetInterviewSessionsByUserID(w http.ResponseWriter, r *http.Request, user database.User) {
	sessions, err := h.DB.GetCompleteSessionsByUserID(r.Context(), user.ID)
	if err != nil {
		slog.Error("interview session lookup failed", "user_id", user.ID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not load interview sessions")
		return
	}

	respondWithJSON(w, http.StatusOK, models.DatabaseSessionsToSessions(sessions))
}
