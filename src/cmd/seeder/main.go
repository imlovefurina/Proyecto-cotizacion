package main

import (
	"alc/model/auth"
	"alc/service"
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// seeder creates (or resets) an administrator account. Credentials come from
// flags, falling back to the ADMIN_NAME / ADMIN_EMAIL / ADMIN_PASSWORD
// environment variables. The database connection uses the same DB_PASSWORD /
// DB_NAME variables and DB_HOST (default `db`) as the server.
func main() {
	name := flag.String("name", envOr("ADMIN_NAME", "Admin"), "Admin display name")
	email := flag.String("email", os.Getenv("ADMIN_EMAIL"), "Admin email (required)")
	password := flag.String("password", os.Getenv("ADMIN_PASSWORD"), "Admin password (required)")
	flag.Parse()

	if *email == "" || *password == "" {
		log.Fatalln("usage: seeder -email <email> -password <password> [-name <name>]\n" +
			"(email/password may also be supplied via ADMIN_EMAIL / ADMIN_PASSWORD)")
	}
	if len(*password) < 8 {
		log.Fatalln("password must be at least 8 characters")
	}

	dbHost := envOr("DB_HOST", "db")
	dburl := fmt.Sprintf("postgres://postgres:%s@%s:5432/%s?sslmode=disable",
		os.Getenv("DB_PASSWORD"),
		dbHost,
		os.Getenv("DB_NAME"),
	)
	dbpool, err := pgxpool.New(context.Background(), dburl)
	if err != nil {
		log.Fatalln("Failed to connect to the database:", err)
	}
	defer dbpool.Close()

	hpass, err := bcrypt.GenerateFromPassword([]byte(*password), 14)
	if err != nil {
		log.Fatalln("Failed to hash password:", err)
	}

	us := service.NewAuthService(dbpool)
	created, err := us.UpsertAdminUser(auth.User{Name: *name, Email: *email}, hpass)
	if err != nil {
		log.Fatalln("Failed to seed admin user:", err)
	}

	if created {
		fmt.Printf("Created admin user %q <%s>\n", *name, *email)
	} else {
		fmt.Printf("Updated existing user <%s>: promoted to ADMIN and reset name/password\n", *email)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
