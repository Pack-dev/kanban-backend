package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/config"
	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/db"
	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/handlers"
	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/middleware"
)

func main() {
	cfg := config.Load()

	conn, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer conn.Close()

	// Dev convenience: PROMOTE_EMAIL=foo@example.com upgrades that user to
	// admin role on startup if they exist. Useful when the database was
	// seeded before RBAC was introduced and every existing user defaults
	// to the 'user' role.
	if promote := strings.TrimSpace(strings.ToLower(os.Getenv("PROMOTE_EMAIL"))); promote != "" {
		res, err := conn.Exec(`UPDATE users SET role = 'admin' WHERE email = $1`, promote)
		if err != nil {
			log.Printf("PROMOTE_EMAIL: update failed: %v", err)
		} else if n, _ := res.RowsAffected(); n > 0 {
			log.Printf("PROMOTE_EMAIL: promoted %s to admin", promote)
		} else {
			log.Printf("PROMOTE_EMAIL: no user with email %q (skipped)", promote)
		}
	}

	r := gin.Default()
	r.Use(middleware.CORS(cfg.CORSOrigin))

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	handlers.RegisterRoutes(r, conn, cfg.JWTSecret)

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatal(err)
	}
}
