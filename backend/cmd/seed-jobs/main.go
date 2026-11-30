package main

import (
	"context"
	"database/sql"
	"log"
	"os"
	"time"

	"github.com/TheSushantKumbhar/get_me_hired/backend/api"
	"github.com/TheSushantKumbhar/get_me_hired/backend/internal/database"
	"github.com/TheSushantKumbhar/get_me_hired/backend/seeds"
	"github.com/joho/godotenv"

	_ "github.com/lib/pq"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("load backend .env: ", err)
	}
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		log.Fatal("DB_URL is not set")
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal("open database: ", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatal("connect to database: ", err)
	}

	apiCfg := &api.APIConfig{DB: database.New(db)}
	inserted, err := seeds.SeedJobs(apiCfg)
	if err != nil {
		log.Fatal("seed jobs: ", err)
	}
	log.Printf("job seeding complete; inserted %d new job(s)", inserted)
}
