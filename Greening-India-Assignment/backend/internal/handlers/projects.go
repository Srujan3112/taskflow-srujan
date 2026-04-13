package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"taskflow/backend/internal/cursor"
	"taskflow/backend/internal/middleware"
	"taskflow/backend/internal/repo"
	"taskflow/backend/internal/utils"
)

func (s *Server) ListProjects(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	limit, after, before, ferr := parseCursorListParams(c.Request)
	if ferr != nil {
		utils.ValidationError(c, ferr)
		return
	}
	projects, total, hasMore, err := s.repo.ListProjects(c.Request.Context(), uid, limit, after, before)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}

	hasMoreNext := hasMore
	hasMorePrev := after != nil && len(projects) > 0
	if before != nil {
		hasMorePrev = hasMore
		if len(projects) > 0 {
			last := projects[len(projects)-1]
			hasMoreNext, err = s.repo.ProjectsHasOlder(c.Request.Context(), uid, cursor.Page{CreatedAt: last.CreatedAt, ID: last.ID})
			if err != nil {
				utils.JSONError(c, http.StatusInternalServerError, "internal error")
				return
			}
		} else {
			hasMoreNext = false
		}
	}

	resp := gin.H{
		"projects":    projects,
		"total":       total,
		"limit":       limit,
		"has_next":    hasMoreNext,
		"has_prev":    hasMorePrev,
		"next_cursor": nil,
		"prev_cursor": nil,
	}
	if hasMoreNext && len(projects) > 0 {
		last := projects[len(projects)-1]
		if enc, err := cursor.Encode(cursor.Page{CreatedAt: last.CreatedAt, ID: last.ID}); err == nil {
			resp["next_cursor"] = enc
		}
	}
	if hasMorePrev && len(projects) > 0 {
		first := projects[0]
		if enc, err := cursor.Encode(cursor.Page{CreatedAt: first.CreatedAt, ID: first.ID}); err == nil {
			resp["prev_cursor"] = enc
		}
	}
	c.JSON(http.StatusOK, resp)
}

type createProjectReq struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

func (s *Server) CreateProject(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	var body createProjectReq
	if err := c.ShouldBindJSON(&body); err != nil {
		utils.ValidationError(c, map[string]string{"body": "invalid json"})
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		utils.ValidationError(c, map[string]string{"name": "is required"})
		return
	}
	p, err := s.repo.CreateProject(c.Request.Context(), strings.TrimSpace(body.Name), body.Description, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (s *Server) GetProject(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	okAccess, err := s.repo.ProjectAccessible(c.Request.Context(), id, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		utils.NotFound(c)
		return
	}
	p, err := s.repo.GetProject(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	tasks, err := s.repo.ListTasksForProject(c.Request.Context(), id)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	members, err := s.repo.ListProjectMembers(c.Request.Context(), id)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":          p.ID,
		"name":        p.Name,
		"description": p.Description,
		"owner_id":    p.OwnerID,
		"created_at":  p.CreatedAt,
		"tasks":       tasks,
		"members":     members,
	})
}

type patchProjectReq struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

func (s *Server) UpdateProject(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	if _, err := s.repo.GetProject(c.Request.Context(), id); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	owner, err := s.repo.IsProjectOwner(c.Request.Context(), id, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !owner {
		utils.Forbidden(c)
		return
	}
	var body patchProjectReq
	if err := c.ShouldBindJSON(&body); err != nil {
		utils.ValidationError(c, map[string]string{"body": "invalid json"})
		return
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) == "" {
		utils.ValidationError(c, map[string]string{"name": "cannot be empty"})
		return
	}
	if body.Name != nil {
		t := strings.TrimSpace(*body.Name)
		body.Name = &t
	}
	p, err := s.repo.UpdateProject(c.Request.Context(), id, body.Name, body.Description)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusOK, p)
}

func (s *Server) DeleteProject(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	if _, err := s.repo.GetProject(c.Request.Context(), id); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	owner, err := s.repo.IsProjectOwner(c.Request.Context(), id, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !owner {
		utils.Forbidden(c)
		return
	}
	if err := s.repo.DeleteProject(c.Request.Context(), id); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) GetProjectStats(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	okAccess, err := s.repo.ProjectAccessible(c.Request.Context(), id, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		utils.NotFound(c)
		return
	}
	byStatus, byAssignee, err := s.repo.TaskStats(c.Request.Context(), id)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"by_status":   byStatus,
		"by_assignee": byAssignee,
	})
}
