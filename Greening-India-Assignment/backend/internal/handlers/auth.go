package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"taskflow/backend/internal/repo"
	"taskflow/backend/internal/utils"
)

type registerReq struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type authUserResp struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type authResp struct {
	Token string       `json:"token"`
	User  authUserResp `json:"user"`
}

func (s *Server) Register(c *gin.Context) {
	var body registerReq
	if err := c.ShouldBindJSON(&body); err != nil {
		utils.ValidationError(c, map[string]string{"body": "invalid json"})
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(body.Name) == "" {
		fields["name"] = "is required"
	}
	if strings.TrimSpace(body.Email) == "" {
		fields["email"] = "is required"
	} else if !strings.Contains(body.Email, "@") {
		fields["email"] = "is invalid"
	}
	if body.Password == "" {
		fields["password"] = "is required"
	} else if len(body.Password) < 8 {
		fields["password"] = "must be at least 8 characters"
	}
	if len(fields) > 0 {
		utils.ValidationError(c, fields)
		return
	}
	hash, err := utils.HashPassword(body.Password)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	u, err := s.repo.CreateUser(c.Request.Context(), strings.TrimSpace(body.Name), strings.TrimSpace(strings.ToLower(body.Email)), hash)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			utils.ValidationError(c, map[string]string{"email": "already taken"})
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	token, err := utils.SignJWT(s.cfg.JWTSecret, u.ID, u.Email)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusCreated, authResp{
		Token: token,
		User: authUserResp{
			ID: u.ID.String(), Name: u.Name, Email: u.Email,
		},
	})
}

func (s *Server) Login(c *gin.Context) {
	var body loginReq
	if err := c.ShouldBindJSON(&body); err != nil {
		utils.ValidationError(c, map[string]string{"body": "invalid json"})
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(body.Email) == "" {
		fields["email"] = "is required"
	}
	if body.Password == "" {
		fields["password"] = "is required"
	}
	if len(fields) > 0 {
		utils.ValidationError(c, fields)
		return
	}
	u, err := s.repo.UserByEmail(c.Request.Context(), strings.TrimSpace(strings.ToLower(body.Email)))
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.Unauthorized(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !utils.CheckPassword(u.Password, body.Password) {
		utils.Unauthorized(c)
		return
	}
	token, err := utils.SignJWT(s.cfg.JWTSecret, u.ID, u.Email)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusOK, authResp{
		Token: token,
		User: authUserResp{
			ID: u.ID.String(), Name: u.Name, Email: u.Email,
		},
	})
}
