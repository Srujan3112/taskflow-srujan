package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"taskflow/backend/internal/cursor"
	"taskflow/backend/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func parseLimit(r *http.Request) int {
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
			if limit > 100 {
				limit = 100
			}
		}
	}
	return limit
}

func parseCursorListParams(r *http.Request) (limit int, after, before *cursor.Page, fieldErr map[string]string) {
	limit = parseLimit(r)
	sa := strings.TrimSpace(r.URL.Query().Get("starting_after"))
	eb := strings.TrimSpace(r.URL.Query().Get("ending_before"))
	if sa != "" && eb != "" {
		return 0, nil, nil, map[string]string{
			"starting_after": "cannot be used together with ending_before",
			"ending_before":  "cannot be used together with starting_after",
		}
	}
	if sa != "" {
		p, err := cursor.Decode(sa)
		if err != nil {
			return 0, nil, nil, map[string]string{"starting_after": "invalid cursor"}
		}
		after = &p
	}
	if eb != "" {
		p, err := cursor.Decode(eb)
		if err != nil {
			return 0, nil, nil, map[string]string{"ending_before": "invalid cursor"}
		}
		before = &p
	}
	return limit, after, before, nil
}

func isValidStatus(s string) bool {
	switch s {
	case "todo", "in_progress", "done":
		return true
	default:
		return false
	}
}

func isValidPriority(s string) bool {
	switch s {
	case "low", "medium", "high":
		return true
	default:
		return false
	}
}

func parseUUIDQuery(r *http.Request, key string) (*uuid.UUID, error) {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return nil, nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func respondInvalidUUIDQuery(c *gin.Context, param string) {
	utils.ValidationError(c, map[string]string{param: "must be a valid uuid"})
}
