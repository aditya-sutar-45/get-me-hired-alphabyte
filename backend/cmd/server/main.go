package main

import (
	"context"
	cryptorand "crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/api"
	"github.com/TheSushantKumbhar/get_me_hired/backend/handlers"
	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/TheSushantKumbhar/get_me_hired/backend/storage"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/joho/godotenv"

	_ "github.com/lib/pq"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Error("failed to load optional .env file", "error", err)
		os.Exit(1)
	}

	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "" {
		appEnv = "development"
	}
	if appEnv != "development" && appEnv != "test" && appEnv != "production" {
		slog.Error("APP_ENV must be development, test, or production")
		os.Exit(1)
	}
	isProduction := appEnv == "production"

	port, err := parsePort(os.Getenv("PORT"))
	if err != nil {
		slog.Error("invalid PORT configuration", "error", err)
		os.Exit(1)
	}

	jwtSecret, err := loadJWTSecret(os.Getenv("JWT_SECRET"), isProduction)
	if err != nil {
		slog.Error("invalid JWT_SECRET configuration", "error", err)
		os.Exit(1)
	}
	cookieSecure, cookieSameSite, err := cookieSettings(
		os.Getenv("COOKIE_SECURE"), os.Getenv("COOKIE_SAMESITE"), isProduction,
	)
	if err != nil {
		slog.Error("invalid cookie configuration", "error", err)
		os.Exit(1)
	}

	corsValue := os.Getenv("CORS_ALLOWED_ORIGINS")
	allowedOrigins := configuredOrigins(corsValue)
	if err := validateOrigins(allowedOrigins, isProduction); err != nil {
		slog.Error("invalid CORS_ALLOWED_ORIGINS configuration", "error", err)
		os.Exit(1)
	}
	if strings.TrimSpace(corsValue) == "" {
		if isProduction {
			slog.Error("CORS_ALLOWED_ORIGINS is required in production")
			os.Exit(1)
		}
		slog.Warn("CORS_ALLOWED_ORIGINS is unset; using the localhost development origin")
	}
	if err := validateLLMServerURL(os.Getenv("LLM_SERVER_URL"), isProduction); err != nil {
		slog.Error("invalid LLM_SERVER_URL configuration", "error", err)
		os.Exit(1)
	}

	dbURL := strings.TrimSpace(os.Getenv("DB_URL"))
	if dbURL == "" {
		slog.Error("DB_URL is required")
		os.Exit(1)
	}
	connString, err := databaseConnectionURL(dbURL, os.Getenv("DB_SSLMODE"), os.Getenv("DB_SSLROOTCERT"))
	if err != nil {
		// Do not log the parser error: it can contain the full URL and credentials.
		slog.Error("DB_URL must be a valid PostgreSQL URL with a host and database name")
		os.Exit(1)
	}

	db, err := sql.Open("postgres", connString)
	if err != nil {
		slog.Error("failed to initialize database driver", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = db.PingContext(startupCtx)
	startupCancel()
	if err != nil {
		slog.Error("database startup check failed", "error", err)
		os.Exit(1)
	}
	slog.Info("database connection verified")

	r2, err := storage.NewR2(storage.Config{
		AccountID:       os.Getenv("R2_ACCOUNT_ID"),
		BucketName:      os.Getenv("R2_BUCKET_NAME"),
		AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
	})
	if err != nil {
		slog.Error("failed to configure R2 object storage", "error", err)
		os.Exit(1)
	}

	apiCfg := api.APIConfig{
		DB:             database.New(db),
		DBConn:         db,
		Storage:        r2,
		JWTSecret:      jwtSecret,
		CookieSecure:   cookieSecure,
		CookieSameSite: cookieSameSite,
	}
	h := handlers.Handler{APIConfig: &apiCfg}
	m := Middleware{APIConfig: &apiCfg}

	router := chi.NewRouter()
	router.Use(requestIDMiddleware)
	router.Use(requestLogMiddleware)
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Link", requestIDHeader},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	v1Router := chi.NewRouter()
	setupRoutes(v1Router, &h, &m)
	router.Mount("/v1", v1Router)

	srv := &http.Server{
		Handler:           router,
		Addr:              ":" + port,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      3 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("HTTP server starting", "port", port, "app_env", appEnv)
		serverErr <- srv.ListenAndServe()
	}()

	shutdownSignals, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case <-shutdownSignals.Done():
		slog.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("graceful shutdown failed", "error", err)
			_ = srv.Close()
		}
		if err := <-serverErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server stopped with an error", "error", err)
		}
	}
}

func parsePort(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "3000", nil
	}
	port, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || port < 1 || port > 65535 {
		return "", errors.New("must be an integer between 1 and 65535")
	}
	return strconv.Itoa(port), nil
}

func loadJWTSecret(value string, production bool) ([]byte, error) {
	secret := []byte(strings.TrimSpace(value))
	if len(secret) >= 32 {
		return secret, nil
	}
	if production {
		return nil, errors.New("must be configured with at least 32 bytes in production")
	}

	secret = make([]byte, 32)
	if _, err := cryptorand.Read(secret); err != nil {
		return nil, fmt.Errorf("generate development JWT secret: %w", err)
	}
	slog.Warn("JWT_SECRET is unset or too short; generated an ephemeral development secret")
	return secret, nil
}

func cookieSettings(secureValue, sameSiteValue string, production bool) (bool, http.SameSite, error) {
	secure := false
	if strings.TrimSpace(secureValue) != "" {
		parsed, err := strconv.ParseBool(strings.TrimSpace(secureValue))
		if err != nil {
			return false, 0, errors.New("COOKIE_SECURE must be true or false")
		}
		secure = parsed
	}
	if production && !secure {
		return false, 0, errors.New("COOKIE_SECURE=true is required in production")
	}

	switch strings.ToLower(strings.TrimSpace(sameSiteValue)) {
	case "", "lax":
		return secure, http.SameSiteLaxMode, nil
	case "strict":
		return secure, http.SameSiteStrictMode, nil
	case "none":
		if !secure {
			return false, 0, errors.New("COOKIE_SECURE=true is required when COOKIE_SAMESITE=none")
		}
		return true, http.SameSiteNoneMode, nil
	default:
		return false, 0, errors.New("COOKIE_SAMESITE must be lax, strict, or none")
	}
}

func validateOrigins(origins []string, production bool) error {
	if len(origins) == 0 {
		return errors.New("at least one origin is required")
	}
	for _, origin := range origins {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Hostname() == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
			return errors.New("each origin must contain only a scheme and host")
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return errors.New("origins must use HTTP or HTTPS")
		}
		if production && parsed.Scheme != "https" {
			return errors.New("production origins must use HTTPS")
		}
	}
	return nil
}

func validateLLMServerURL(value string, production bool) error {
	value = strings.TrimSpace(value)
	if value == "" {
		if production {
			return errors.New("LLM_SERVER_URL is required in production")
		}
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("must be an HTTP(S) base URL without credentials, query, or fragment")
	}
	return nil
}

func configuredOrigins(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{"http://localhost:5173"}
	}
	origins := make([]string, 0)
	for _, origin := range strings.Split(value, ",") {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

func databaseConnectionURL(rawURL, sslMode, sslRootCert string) (string, error) {
	conn, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (conn.Scheme != "postgres" && conn.Scheme != "postgresql") || conn.Hostname() == "" || strings.Trim(conn.Path, "/") == "" {
		return "", errors.New("invalid PostgreSQL URL")
	}
	query, err := url.ParseQuery(conn.RawQuery)
	if err != nil {
		return "", errors.New("invalid PostgreSQL URL query")
	}
	if strings.TrimSpace(sslMode) == "" {
		sslMode = query.Get("sslmode")
	}
	if sslMode != "" {
		sslMode = strings.ToLower(strings.TrimSpace(sslMode))
		switch sslMode {
		case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
		default:
			return "", errors.New("invalid DB_SSLMODE")
		}
		query.Set("sslmode", sslMode)
	}
	if sslRootCert != "" {
		query.Set("sslrootcert", sslRootCert)
	}
	conn.RawQuery = query.Encode()
	return conn.String(), nil
}
