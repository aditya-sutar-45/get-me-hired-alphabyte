package handlers

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/TheSushantKumbhar/get_me_hired/backend/models"
	"github.com/TheSushantKumbhar/get_me_hired/backend/utils"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func HandlerRegisterUser(w http.ResponseWriter, r *http.Request, h Handler, form MultipartForm) {
	username := form.Fields["username"]
	email := form.Fields["email"]
	passwordStr := form.Fields["password"]
	resume, ok := form.Files["resume"]
	if !ok || len(resume.Data) == 0 {
		RespondWithErr(w, http.StatusBadRequest, "failed to read resume...")
		return
	}

	password, err := bcrypt.GenerateFromPassword([]byte(passwordStr), 14)
	if err != nil {
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong!")
		return
	}

	if h.Storage == nil {
		RespondWithErr(w, http.StatusInternalServerError, "object storage is unavailable")
		return
	}
	resumeKey := "resumes/" + uuid.NewString() + ".pdf"
	contentType := resume.ContentType
	if contentType == "" {
		contentType = "application/pdf"
	}
	if err := h.Storage.Put(r.Context(), resumeKey, contentType, resume.Data); err != nil {
		log.Printf("failed to upload resume to R2: %v", err)
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "failed to store resume")
		return
	}
	resumeURL, err := h.Storage.PresignGet(r.Context(), resumeKey, signedURLLifetime)
	if err != nil {
		log.Printf("failed to sign R2 resume URL: %v", err)
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "failed to process resume")
		return
	}
	parsedResume, err := parseResume(r.Context(), resumeURL)
	if err != nil {
		log.Println("error parsing resume: ", err)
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
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong creating the user")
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
		deleteUncommittedObject(h, resumeKey)
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong creating the user")
		return
	}

	respondWithJSON(w, http.StatusCreated, models.DatabaseUserToUser(user, userProfile))
}

func HandlerRegisterCompany(w http.ResponseWriter, r *http.Request, h Handler, fields map[string]string) {
	username := fields["username"]
	email := fields["email"]
	passwordStr := fields["password"]
	companyName := fields["company_name"]
	companyWebsite := fields["company_website"]
	companyDescription := fields["company_description"]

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
		RespondWithErr(w, http.StatusInternalServerError, "something went wrong creating the user")
		return
	}

	respondWithJSON(w, http.StatusCreated, models.DatabaseCompanyToCompany(user, companyProfile))
}

func HandlerGetProfileByRole(w http.ResponseWriter, r *http.Request, h Handler, user database.User) {
	if user.Role == "user" || user.Role == "admin" {
		userProfile, err := h.DB.GetUserProfileByID(r.Context(), user.ID)
		if err != nil {
			RespondWithErr(w, http.StatusNotFound, "user not found")
			return
		}

		respondWithJSON(w, http.StatusAccepted, models.DatabaseUserToUser(user, userProfile))
		return
	}
	if user.Role == "company" {
		companyProfile, err := h.DB.GetCompanyProfileByID(r.Context(), user.ID)
		if err != nil {
			RespondWithErr(w, http.StatusNotFound, "user not found")
			return
		}
		respondWithJSON(w, http.StatusAccepted, models.DatabaseCompanyToCompany(user, companyProfile))
		return
	}
}
