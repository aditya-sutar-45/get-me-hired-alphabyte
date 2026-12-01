package handlers

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/models"
	"github.com/TheSushantKumbhar/get_me_hired/backend/utils"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

func (h Handler) HandlerCreateUser(w http.ResponseWriter, r *http.Request) {
	form, err := readMultipartForm(w, r)
	if err != nil {
		slog.Warn("rejected invalid multipart registration request", "error", err)
		RespondWithErr(w, http.StatusBadRequest, "failed to parse form")
		return
	}

	role := form.Fields["role"]
	if role != "user" && role != "company" {
		RespondWithErr(w, http.StatusBadRequest, "invalid role")
		return
	}

	if role == "user" {
		HandlerRegisterUser(w, r, h, form)
	} else {
		HandlerRegisterCompany(w, r, h, form.Fields)
	}
}

func (h Handler) HandlerLogin(w http.ResponseWriter, r *http.Request) {
	type Parameters struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	params := Parameters{}
	if err := decodeJSONRequest(w, r, &params, 64<<10); err != nil {
		RespondWithErr(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	username, err := validateLoginFields(params.Username, params.Password)
	if err != nil {
		RespondWithErr(w, http.StatusBadRequest, "username and password are required")
		return
	}
	params.Username = username

	user, err := h.DB.GetUserByUsername(r.Context(), params.Username)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("login database lookup failed", "error", err)
		}
		RespondWithErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(params.Password))
	if err != nil {
		RespondWithErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	token, err := utils.SignUserToken(user.ID, h.JWTSecret, 24*time.Hour)
	if err != nil {
		slog.Error("failed to sign login token", "error", err)
		RespondWithErr(w, http.StatusInternalServerError, "could not create session")
		return
	}

	cookie := http.Cookie{
		Name:     "jwt",
		Value:    token,
		Expires:  time.Now().Add(time.Hour * 24), // 1 day
		HttpOnly: true,
		Secure:   h.CookieSecure,
		SameSite: h.CookieSameSite,
		// Keep the original /v1 scope so an older jwt cookie with the browser's
		// default /v1 path is replaced instead of shadowing this new session.
		Path: "/v1",
	}
	usePartitionedCookie := h.CookieSecure && h.CookieSameSite == http.SameSiteNoneMode
	if usePartitionedCookie {
		// Remove a legacy unpartitioned cookie so it cannot shadow the new
		// cookie in browsers that still allow third-party cookies.
		http.SetCookie(w, &http.Cookie{
			Name:     "jwt",
			Value:    "",
			Expires:  time.Unix(1, 0),
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   h.CookieSecure,
			SameSite: h.CookieSameSite,
			Path:     "/v1",
		})
		cookie.Partitioned = true
	}

	http.SetCookie(w, &cookie)
	type Response struct {
		Message string `json:"message"`
		Token   string `json:"token"`
	}
	res := Response{
		Message: "login success",
		Token:   token,
	}
	respondWithJSON(w, 200, res)
}

func (h Handler) HandlerUser(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("jwt")
	if err != nil {
		RespondWithErr(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	userID, err := utils.ParseUserToken(cookie.Value, h.JWTSecret)
	if err != nil {
		RespondWithErr(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	user, err := h.DB.GetUserByID(r.Context(), userID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("failed to load current user", "error", err)
		}
		RespondWithErr(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	HandlerGetProfileByRole(w, r, h, user)
}

func (h Handler) HandlerLogout(w http.ResponseWriter, r *http.Request) {
	for _, path := range []string{"/v1", "/"} {
		for _, partitioned := range []bool{false, true} {
			if partitioned && (!h.CookieSecure || h.CookieSameSite != http.SameSiteNoneMode) {
				continue
			}
			cookie := http.Cookie{
				Name:        "jwt",
				Value:       "",
				Expires:     time.Now().Add(-time.Hour),
				MaxAge:      -1,
				HttpOnly:    true,
				Secure:      h.CookieSecure,
				SameSite:    h.CookieSameSite,
				Path:        path,
				Partitioned: partitioned,
			}
			http.SetCookie(w, &cookie)
		}
	}

	type Response struct {
		Message string `json:"message"`
	}
	res := Response{
		Message: "logout success",
	}
	respondWithJSON(w, 200, res)
}

func (h Handler) HandlerFindUserByUsername(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	username = strings.TrimSpace(username)
	if err := validateUsername(username); err != nil {
		RespondWithErr(w, http.StatusBadRequest, "invalid username")
		return
	}

	user, err := h.DB.GetUserByUsername(r.Context(), username)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("user lookup failed", "error", err)
		}
		RespondWithErr(w, http.StatusNotFound, "User Not Found")
		return
	}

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

	slog.Error("user has unsupported account role", "user_id", user.ID)
	RespondWithErr(w, http.StatusNotFound, "user not found")
}
