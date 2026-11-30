// Package api
package api

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
)

type ObjectStorage interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	PresignGet(ctx context.Context, key string, expires time.Duration) (string, error)
	Delete(ctx context.Context, key string) error
}

type APIConfig struct {
	DB             *database.Queries
	DBConn         *sql.DB
	Storage        ObjectStorage
	JWTSecret      []byte
	CookieSecure   bool
	CookieSameSite http.SameSite
}
