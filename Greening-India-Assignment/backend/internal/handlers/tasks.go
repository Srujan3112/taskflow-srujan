package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"taskflow/backend/internal/cursor"
	"taskflow/backend/internal/middleware"
	"taskflow/backend/internal/repo"
	"taskflow/backend/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (s *Server) ListTasks(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	pid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	okAccess, err := s.repo.ProjectAccessible(c.Request.Context(), pid, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		utils.NotFound(c)
		return
	}
	var status *string
	if st := c.Query("status"); st != "" {
		if !isValidStatus(st) {
			utils.ValidationError(c, map[string]string{"status": "invalid"})
			return
		}
		status = &st
	}
	assignee, err := parseUUIDQuery(c.Request, "assignee")
	if err != nil {
		respondInvalidUUIDQuery(c, "assignee")
		return
	}
	limit, after, before, ferr := parseCursorListParams(c.Request)
	if ferr != nil {
		utils.ValidationError(c, ferr)
		return
	}
	tasks, total, hasMore, err := s.repo.ListTasks(c.Request.Context(), pid, status, assignee, limit, after, before)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}

	hasMoreNext := hasMore
	hasMorePrev := after != nil && len(tasks) > 0
	if before != nil {
		hasMorePrev = hasMore
		if len(tasks) > 0 {
			last := tasks[len(tasks)-1]
			hasMoreNext, err = s.repo.TasksHasOlder(c.Request.Context(), pid, status, assignee, cursor.Page{CreatedAt: last.CreatedAt, ID: last.ID})
			if err != nil {
				utils.JSONError(c, http.StatusInternalServerError, "internal error")
				return
			}
		} else {
			hasMoreNext = false
		}
	}

	resp := gin.H{
		"tasks":       tasks,
		"total":       total,
		"limit":       limit,
		"has_next":    hasMoreNext,
		"has_prev":    hasMorePrev,
		"next_cursor": nil,
		"prev_cursor": nil,
	}
	if hasMoreNext && len(tasks) > 0 {
		last := tasks[len(tasks)-1]
		if enc, err := cursor.Encode(cursor.Page{CreatedAt: last.CreatedAt, ID: last.ID}); err == nil {
			resp["next_cursor"] = enc
		}
	}
	if hasMorePrev && len(tasks) > 0 {
		first := tasks[0]
		if enc, err := cursor.Encode(cursor.Page{CreatedAt: first.CreatedAt, ID: first.ID}); err == nil {
			resp["prev_cursor"] = enc
		}
	}
	c.JSON(http.StatusOK, resp)
}

type createTaskReq struct {
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	Priority    string     `json:"priority"`
	AssigneeID  *uuid.UUID `json:"assignee_id"`
	DueDate     *string    `json:"due_date"`
}

func (s *Server) CreateTask(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	pid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	okAccess, err := s.repo.ProjectAccessible(c.Request.Context(), pid, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		utils.NotFound(c)
		return
	}
	var body createTaskReq
	if err := c.ShouldBindJSON(&body); err != nil {
		utils.ValidationError(c, map[string]string{"body": "invalid json"})
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(body.Title) == "" {
		fields["title"] = "is required"
	}
	if body.Priority == "" {
		body.Priority = "medium"
	}
	if !isValidPriority(body.Priority) {
		fields["priority"] = "invalid"
	}
	if len(fields) > 0 {
		utils.ValidationError(c, fields)
		return
	}
	t, err := s.repo.CreateTask(c.Request.Context(), pid, strings.TrimSpace(body.Title), body.Description, body.Priority, body.AssigneeID, body.DueDate, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusCreated, t)
}

type patchTaskRaw struct {
	Title       *string          `json:"title"`
	Description *string          `json:"description"`
	Status      *string          `json:"status"`
	Priority    *string          `json:"priority"`
	AssigneeID  *json.RawMessage `json:"assignee_id"`
	DueDate     *json.RawMessage `json:"due_date"`
}

func (s *Server) UpdateTask(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	tid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	task, err := s.repo.GetTask(c.Request.Context(), tid)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	okAccess, err := s.repo.ProjectAccessible(c.Request.Context(), task.ProjectID, uid)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !okAccess {
		utils.NotFound(c)
		return
	}
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		utils.ValidationError(c, map[string]string{"body": "invalid"})
		return
	}
	var raw patchTaskRaw
	if err := json.Unmarshal(bodyBytes, &raw); err != nil {
		utils.ValidationError(c, map[string]string{"body": "invalid json"})
		return
	}
	patch := repo.TaskPatch{}
	if raw.Title != nil {
		if strings.TrimSpace(*raw.Title) == "" {
			utils.ValidationError(c, map[string]string{"title": "cannot be empty"})
			return
		}
		t := strings.TrimSpace(*raw.Title)
		patch.Title = &t
	}
	if raw.Description != nil {
		patch.Description = raw.Description
	}
	if raw.Status != nil {
		if !isValidStatus(*raw.Status) {
			utils.ValidationError(c, map[string]string{"status": "invalid"})
			return
		}
		patch.Status = raw.Status
	}
	if raw.Priority != nil {
		if !isValidPriority(*raw.Priority) {
			utils.ValidationError(c, map[string]string{"priority": "invalid"})
			return
		}
		patch.Priority = raw.Priority
	}
	if raw.AssigneeID != nil {
		patch.AssigneeSet = true
		if string(*raw.AssigneeID) == "null" {
			patch.Assignee = nil
		} else {
			var aid uuid.UUID
			if err := json.Unmarshal(*raw.AssigneeID, &aid); err != nil {
				utils.ValidationError(c, map[string]string{"assignee_id": "invalid"})
				return
			}
			patch.Assignee = &aid
		}
	}
	if raw.DueDate != nil {
		patch.DueSet = true
		if string(*raw.DueDate) == "null" {
			patch.Due = ptrString("")
		} else {
			var ds string
			if err := json.Unmarshal(*raw.DueDate, &ds); err != nil {
				utils.ValidationError(c, map[string]string{"due_date": "invalid"})
				return
			}
			patch.Due = &ds
		}
	}
	updated, err := s.repo.UpdateTask(c.Request.Context(), tid, patch)
	if err != nil {
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.JSON(http.StatusOK, updated)
}

func ptrString(s string) *string { return &s }

func (s *Server) DeleteTask(c *gin.Context) {
	uid, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		utils.Unauthorized(c)
		return
	}
	tid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.NotFound(c)
		return
	}
	owner, creator, _, err := s.repo.TaskProjectOwnerOrCreator(c.Request.Context(), tid, uid)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	if !owner && !creator {
		utils.Forbidden(c)
		return
	}
	if err := s.repo.DeleteTask(c.Request.Context(), tid); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			utils.NotFound(c)
			return
		}
		utils.JSONError(c, http.StatusInternalServerError, "internal error")
		return
	}
	c.Status(http.StatusNoContent)
}
