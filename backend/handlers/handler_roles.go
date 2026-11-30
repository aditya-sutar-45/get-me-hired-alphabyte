package handlers

import (
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/TheSushantKumbhar/get_me_hired/backend/models"
	"github.com/TheSushantKumbhar/get_me_hired/backend/utils"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func HandlerRegisterUser(w http.ResponseWriter, r *http.Request, h Handler, form MultipartForm) {
	username, email, err := validateRegistrationFields(
		form.Fields["username"], form.Fields["email"], form.Fields["password"],
	)
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, err.Error())
		return
	}
	passwordStr := form.Fields["password"]
	resume, ok := form.Files["resume"]
	if !ok || len(resume.Data) == 0 {
		RespondWithErr(w, http.StatusBadRequest, "resume PDF is required")
		return
	}
	if err := validatePDFUpload(resume, "resume"); err != nil {
		RespondWithErr(w, http.StatusBadRequest, err.Error())
		return
	}

	password, err := bcrypt.GenerateFromPassword([]byte(passwordStr), 14)
	if err != nil {
		slog.Error("failed to hash user password", "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong!")
		return
	}

	if h.Storage == nil {
		RespondWithErr(w, http.StatusInternalServerError, "object storage is unavailable")
		return
	}
	resumeKey := "resumes/" + uuid.NewString() + ".pdf"
	if err := h.Storage.Put(r.Context(), resumeKey, "application/pdf", resume.Data); err != nil {
		slog.Error("failed to upload resume to R2", "error", err)
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "failed to store resume")
		return
	}
	resumeURL, err := h.Storage.PresignGet(r.Context(), resumeKey, signedURLLifetime)
	if err != nil {
		slog.Error("failed to sign R2 resume URL", "error", err)
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "failed to process resume")
		return
	}
	parsedResume, err := parseResume(r.Context(), resumeURL)
	if err != nil {
		slog.Error("LLM resume parsing failed", "error", err)
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "error parsing the resume")
		return
	}

	user, err := h.DB.CreateUser(r.Context(), database.CreateUserParams{
		ID:        uuid.New(),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Username:  username,
		Password:  string(password),
		Email:     email,
		Role:      "user",
	})
	if err != nil {
		slog.Error("user record creation failed")
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "could not create user")
		return
	}

	userProfile, err := h.DB.CreateUserProfile(r.Context(), database.CreateUserProfileParams{
		UserID: user.ID,
		ResumePath: sql.NullString{
			String: resumeKey,
			Valid:  true,
		},
		ParsedResume: sql.NullString{
			String: parsedResume,
			Valid:  true,
		},
	})
	if err != nil {
		slog.Error("user profile creation failed", "user_id", user.ID, "error", err)
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "could not create user profile")
		return
	}

	respondWithJSON(w, http.StatusCreated, models.DatabaseUserToUser(user, userProfile))
}

func HandlerRegisterCompany(w http.ResponseWriter, r *http.Request, h Handler, fields map[string]string) {
	username, email, err := validateRegistrationFields(fields["username"], fields["email"], fields["password"])
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, err.Error())
		return
	}
	passwordStr := fields["password"]
	companyName, companyWebsite, companyDescription, err := validateCompanyFields(
		fields["company_name"], fields["company_website"], fields["company_description"],
	)
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, err.Error())
		return
	}

	password, err := utils.GeneratePassword(passwordStr)
	if err != nil {
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong hashing password")
		return
	}

	user, err := h.DB.CreateUser(r.Context(), database.CreateUserParams{
		ID:        uuid.New(),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Username:  username,
		Password:  string(password),
		Email:     email,
		Role:      "company",
	})
	if err != nil {
		slog.Error("company user record creation failed")
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong creating user")
		return
	}

	companyProfile, err := h.DB.CreateCompanyProfile(r.Context(), database.CreateCompanyProfileParams{
		UserID:             user.ID,
		CompanyName:        companyName,
		CompanyWebsite:     companyWebsite,
		CompanyDescription: companyDescription,
	})
	if err != nil {
		slog.Error("company profile creation failed", "user_id", user.ID, "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong creating the user")
		return
	}

	respondWithJSON(w, http.StatusCreated, models.DatabaseCompanyToCompany(user, companyProfile))
}

func HandlerGetProfileByRole(w http.ResponseWriter, r *http.Request, h Handler, user database.User) {
	if user.Role == "user" || user.Role == "admin" {
		userProfile, err := h.DB.GetUserProfileByID(r.Context(), user.ID)
		if err != nil {
			slog.Error("user profile lookup failed", "user_id", user.ID, "error", err)
			RespondWithErr(w, http.StatusNotFound, "user not found")
			return
		}

		respondWithJSON(w, http.StatusAccepted, models.DatabaseUserToUser(user, userProfile))
		return
	}
	if user.Role == "company" {
		companyProfile, err := h.DB.GetCompanyProfileByID(r.Context(), user.ID)
		if err != nil {
			slog.Error("company profile lookup failed", "user_id", user.ID, "error", err)
			RespondWithErr(w, http.StatusNotFound, "user not found")
			return
		}
		respondWithJSON(w, http.StatusAccepted, models.DatabaseCompanyToCompany(user, companyProfile))
		return
	}
	RespondWithErr(w, http.StatusNotFound, "user not found")
}
