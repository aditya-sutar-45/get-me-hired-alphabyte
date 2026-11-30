package main

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"github.com/TheSushantKumbhar/get_me_hired/backend/api"
	"github.com/TheSushantKumbhar/get_me_hired/backend/handlers"
	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/TheSushantKumbhar/get_me_hired/backend/utils"
)

type Middleware struct {
	*api.APIConfig
}

type authedHandler func(http.ResponseWriter, *http.Request, database.User)

func (m Middleware) middlwareAuth(next authedHandler) http.HandlerFunc {
	return m.authenticate(next, false)
}

func (m Middleware) middlwareCompanyAuth(next authedHandler) http.HandlerFunc {
	return m.authenticate(next, true)
}

func (m Middleware) authenticate(next authedHandler, companyOnly bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("jwt")
		if err != nil {
			handlers.RespondWithErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		userID, err := utils.ParseUserToken(cookie.Value, m.JWTSecret)
		if err != nil {
			handlers.RespondWithErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		user, err := m.DB.GetUserByID(r.Context(), userID)
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				slog.Error("failed to load authenticated user", "error", err)
			}
			handlers.RespondWithErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		if companyOnly && user.Role != "company" {
			handlers.RespondWithErr(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r, user)
	}
}
