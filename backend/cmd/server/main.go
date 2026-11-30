package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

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
	err := godotenv.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatalln("error loading env: ", err)
	}
	portString := os.Getenv("PORT")
	if portString == "" {
		log.Fatalln("Port not found in env!")
	}
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		log.Fatalln("db url not found in env!")
	}

	connString, err := databaseConnectionURL(dbURL, os.Getenv("DB_SSLMODE"), os.Getenv("DB_SSLROOTCERT"))
	if err != nil {
		log.Fatalln("error parsing the database url: ", err)
	}

	db, err := sql.Open("postgres", connString)
	if err != nil {
		log.Fatalln("error opening db!")
	}
	log.Println("connected to database")

	DB := database.New(db)
	r2, err := storage.NewR2(storage.Config{
		AccountID:       os.Getenv("R2_ACCOUNT_ID"),
		BucketName:      os.Getenv("R2_BUCKET_NAME"),
		AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
	})
	if err != nil {
		log.Fatal(err)
	}
	apiCfg := api.APIConfig{
		DB:      DB,
		Storage: r2,
	}

	h := handlers.Handler{
		APIConfig: &apiCfg,
	}

	m := Middleware{
		APIConfig: &apiCfg,
	}

	router := chi.NewRouter()
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   configuredOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	v1Router := chi.NewRouter()

	setupRoutes(v1Router, &h, &m)

	router.Mount("/v1", v1Router)

	srv := &http.Server{
		Handler: router,
		Addr:    ":" + portString,
	}

	log.Printf("Server Starting on PORT: %v\n", portString)
	err = srv.ListenAndServe()
	if err != nil {
		log.Fatal(err)
	}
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
	conn, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	query, err := url.ParseQuery(conn.RawQuery)
	if err != nil {
		return "", err
	}
	if sslMode != "" {
		query.Set("sslmode", sslMode)
	}
	if sslRootCert != "" {
		query.Set("sslrootcert", sslRootCert)
	}
	conn.RawQuery = query.Encode()
	return conn.String(), nil
}
