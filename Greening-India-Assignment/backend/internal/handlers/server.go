package handlers

import (
	"go.uber.org/zap"
	"taskflow/backend/internal/config"
	"taskflow/backend/internal/repo"
)

// Server wires HTTP handlers to config, storage, and logging.
type Server struct {
	cfg  *config.Config
	repo *repo.Repo
	log  *zap.Logger
}

func NewServer(cfg *config.Config, r *repo.Repo, log *zap.Logger) *Server {
	return &Server{cfg: cfg, repo: r, log: log}
}

// Logger returns the request-scoped zap logger (for middleware outside this package).
func (s *Server) Logger() *zap.Logger { return s.log }
