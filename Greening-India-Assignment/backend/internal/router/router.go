package router

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"taskflow/backend/internal/config"
	"taskflow/backend/internal/handlers"
	"taskflow/backend/internal/middleware"
)

// NewEngine returns a Gin engine with routes and middleware wired for cfg and s.
func NewEngine(cfg *config.Config, s *handlers.Server) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(handlers.ZapRequestLog(s.Logger()))
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.CORSOrigin},
		AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300 * time.Second,
	}))

	r.POST("/auth/register", s.Register)
	r.POST("/auth/login", s.Login)

	authz := r.Group("")
	authz.Use(middleware.Authenticate(cfg.JWTSecret))
	{
		authz.GET("/projects", s.ListProjects)
		authz.POST("/projects", s.CreateProject)
		authz.GET("/projects/:id/stats", s.GetProjectStats)
		authz.GET("/projects/:id/tasks", s.ListTasks)
		authz.POST("/projects/:id/tasks", s.CreateTask)
		authz.GET("/projects/:id", s.GetProject)
		authz.PATCH("/projects/:id", s.UpdateProject)
		authz.DELETE("/projects/:id", s.DeleteProject)
		authz.PATCH("/tasks/:id", s.UpdateTask)
		authz.DELETE("/tasks/:id", s.DeleteTask)
	}
	return r
}
