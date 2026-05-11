package handlers

import (
	"database/sql"

	"github.com/gin-gonic/gin"

	"github.com/hpktechnology/workshop-claude-todo-list/backend/internal/middleware"
)

// RegisterRoutes mounts every API route on r. Shared between cmd/server/main.go
// and the test helper so production wiring and tests can't drift.
//
// Auth-required routes are nested inside the `protected` group; public routes
// (register / login) stay on the bare /api group.
func RegisterRoutes(r *gin.Engine, conn *sql.DB, jwtSecret string) {
	authH := &AuthHandler{DB: conn, JWTSecret: jwtSecret}
	boardsH := &BoardsHandler{DB: conn}
	columnsH := &ColumnsHandler{DB: conn}
	cardsH := &CardsHandler{DB: conn}
	labelsH := &LabelsHandler{DB: conn}
	checklistH := &ChecklistHandler{DB: conn}
	adminH := &AdminHandler{DB: conn}

	api := r.Group("/api")
	api.POST("/auth/register", authH.Register)
	api.POST("/auth/login", authH.Login)

	protected := api.Group("")
	protected.Use(middleware.RequireAuth(jwtSecret))

	protected.POST("/auth/logout", authH.Logout)

	protected.GET("/boards", boardsH.List)
	protected.POST("/boards", boardsH.Create)
	protected.GET("/boards/:id", boardsH.GetHydrated)
	protected.PUT("/boards/:id", boardsH.Update)
	protected.DELETE("/boards/:id", boardsH.Delete)

	protected.POST("/boards/:id/columns", columnsH.Create)
	protected.PUT("/columns/:id", columnsH.Update)
	protected.DELETE("/columns/:id", columnsH.Delete)

	protected.POST("/columns/:id/cards", cardsH.Create)
	protected.PUT("/cards/:id", cardsH.Update)
	protected.DELETE("/cards/:id", cardsH.Delete)

	// Labels — board-scoped CRUD plus attach/detach against a card.
	protected.POST("/boards/:id/labels", labelsH.Create)
	protected.PUT("/labels/:id", labelsH.Update)
	protected.DELETE("/labels/:id", labelsH.Delete)
	protected.POST("/cards/:id/labels", labelsH.Attach)
	protected.DELETE("/cards/:id/labels/:labelId", labelsH.Detach)

	// Checklist items — card-scoped create, per-item update/delete.
	protected.POST("/cards/:id/checklist", checklistH.Create)
	protected.PUT("/checklist/:id", checklistH.Update)
	protected.DELETE("/checklist/:id", checklistH.Delete)

	// Admin-only routes — authenticated AND role=admin.
	admin := protected.Group("/admin")
	admin.Use(middleware.RequireAdmin())
	admin.GET("/users", adminH.ListUsers)
	admin.PUT("/users/:id/role", adminH.SetRole)
	admin.DELETE("/users/:id", adminH.DeleteUser)
	admin.GET("/boards", adminH.ListBoards)
}
