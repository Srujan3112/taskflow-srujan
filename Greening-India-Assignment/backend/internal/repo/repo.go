package repo

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"taskflow/backend/internal/cursor"
	"taskflow/backend/internal/models"
)

var ErrNotFound = errors.New("not found")

type Repo struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) CreateUser(ctx context.Context, name, email, passwordHash string) (*models.User, error) {
	const q = `
INSERT INTO users (name, email, password)
VALUES ($1, $2, $3)
RETURNING id, name, email, password, created_at`
	var u models.User
	err := r.pool.QueryRow(ctx, q, name, email, passwordHash).Scan(
		&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repo) UserByEmail(ctx context.Context, email string) (*models.User, error) {
	const q = `SELECT id, name, email, password, created_at FROM users WHERE email = $1`
	var u models.User
	err := r.pool.QueryRow(ctx, q, email).Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repo) UserByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	const q = `SELECT id, name, email, password, created_at FROM users WHERE id = $1`
	var u models.User
	err := r.pool.QueryRow(ctx, q, id).Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// ProjectAccessible returns true if user is owner or has a task in the project (assignee or creator).
func (r *Repo) ProjectAccessible(ctx context.Context, projectID, userID uuid.UUID) (bool, error) {
	const q = `
SELECT EXISTS (
  SELECT 1 FROM projects p WHERE p.id = $1 AND p.owner_id = $2
  UNION ALL
  SELECT 1 FROM tasks t
  WHERE t.project_id = $1 AND (t.assignee_id = $2 OR t.creator_id = $2)
  LIMIT 1
)`
	var ok bool
	err := r.pool.QueryRow(ctx, q, projectID, userID).Scan(&ok)
	return ok, err
}

func (r *Repo) IsProjectOwner(ctx context.Context, projectID, userID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND owner_id = $2)`
	var ok bool
	err := r.pool.QueryRow(ctx, q, projectID, userID).Scan(&ok)
	return ok, err
}

// ListProjects returns projects visible to the user, ordered by created_at DESC, id DESC.
// startingAfter: rows strictly older than this position (next page forward).
// endingBefore: rows strictly newer than this position (previous page); mutually exclusive with startingAfter in the handler.
func (r *Repo) ListProjects(ctx context.Context, userID uuid.UUID, limit int, startingAfter, endingBefore *cursor.Page) ([]models.Project, int, bool, error) {
	countQ := `
SELECT COUNT(DISTINCT p.id) FROM projects p
LEFT JOIN tasks t ON t.project_id = p.id
WHERE p.owner_id = $1 OR t.assignee_id = $1 OR t.creator_id = $1`
	var total int
	if err := r.pool.QueryRow(ctx, countQ, userID).Scan(&total); err != nil {
		return nil, 0, false, err
	}

	const base = `
WITH visible AS (
  SELECT DISTINCT p2.id
  FROM projects p2
  LEFT JOIN tasks t ON t.project_id = p2.id
  WHERE p2.owner_id = $1 OR t.assignee_id = $1 OR t.creator_id = $1
)
SELECT p.id, p.name, p.description, p.owner_id, p.created_at
FROM projects p
JOIN visible v ON v.id = p.id`

	fetch := limit + 1
	var (
		rows pgx.Rows
		err  error
	)
	switch {
	case startingAfter != nil:
		q := base + `
WHERE (p.created_at, p.id) < ($2::timestamptz, $3::uuid)
ORDER BY p.created_at DESC, p.id DESC
LIMIT $4`
		rows, err = r.pool.Query(ctx, q, userID, startingAfter.CreatedAt, startingAfter.ID, fetch)
	case endingBefore != nil:
		q := base + `
WHERE (p.created_at, p.id) > ($2::timestamptz, $3::uuid)
ORDER BY p.created_at ASC, p.id ASC
LIMIT $4`
		rows, err = r.pool.Query(ctx, q, userID, endingBefore.CreatedAt, endingBefore.ID, fetch)
	default:
		q := base + `
ORDER BY p.created_at DESC, p.id DESC
LIMIT $2`
		rows, err = r.pool.Query(ctx, q, userID, fetch)
	}
	if err != nil {
		return nil, 0, false, err
	}
	defer rows.Close()
	var out []models.Project
	for rows.Next() {
		var p models.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.CreatedAt); err != nil {
			return nil, 0, false, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, false, err
	}
	if endingBefore != nil {
		reverseProjects(out)
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return out, total, hasMore, nil
}

func reverseProjects(p []models.Project) {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
}

// ProjectsHasOlder reports whether any visible project sorts strictly older than `last` (created_at DESC, id DESC).
func (r *Repo) ProjectsHasOlder(ctx context.Context, userID uuid.UUID, last cursor.Page) (bool, error) {
	const q = `
WITH visible AS (
  SELECT DISTINCT p2.id
  FROM projects p2
  LEFT JOIN tasks t ON t.project_id = p2.id
  WHERE p2.owner_id = $1 OR t.assignee_id = $1 OR t.creator_id = $1
)
SELECT EXISTS (
  SELECT 1 FROM projects p
  JOIN visible v ON v.id = p.id
  WHERE (p.created_at, p.id) < ($2::timestamptz, $3::uuid)
)`
	var ok bool
	err := r.pool.QueryRow(ctx, q, userID, last.CreatedAt, last.ID).Scan(&ok)
	return ok, err
}

// TasksHasOlder reports whether another task row matches filters and sorts older than `last`.
func (r *Repo) TasksHasOlder(ctx context.Context, projectID uuid.UUID, status *string, assignee *uuid.UUID, last cursor.Page) (bool, error) {
	baseWhere := `project_id = $1`
	args := []any{projectID}
	argPos := 2
	if status != nil {
		baseWhere += fmt.Sprintf(" AND status = $%d", argPos)
		args = append(args, *status)
		argPos++
	}
	if assignee != nil {
		baseWhere += fmt.Sprintf(" AND assignee_id = $%d", argPos)
		args = append(args, *assignee)
		argPos++
	}
	baseWhere += fmt.Sprintf(" AND (created_at, id) < ($%d::timestamptz, $%d::uuid)", argPos, argPos+1)
	args = append(args, last.CreatedAt, last.ID)
	q := `SELECT EXISTS (SELECT 1 FROM tasks WHERE ` + baseWhere + `)`
	var ok bool
	err := r.pool.QueryRow(ctx, q, args...).Scan(&ok)
	return ok, err
}

func (r *Repo) CreateProject(ctx context.Context, name string, description *string, ownerID uuid.UUID) (*models.Project, error) {
	const q = `
INSERT INTO projects (name, description, owner_id)
VALUES ($1, $2, $3)
RETURNING id, name, description, owner_id, created_at`
	var p models.Project
	err := r.pool.QueryRow(ctx, q, name, description, ownerID).Scan(
		&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Repo) GetProject(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	const q = `SELECT id, name, description, owner_id, created_at FROM projects WHERE id = $1`
	var p models.Project
	err := r.pool.QueryRow(ctx, q, id).Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Repo) UpdateProject(ctx context.Context, id uuid.UUID, name *string, description *string) (*models.Project, error) {
	p, err := r.GetProject(ctx, id)
	if err != nil {
		return nil, err
	}
	if name != nil {
		p.Name = *name
	}
	if description != nil {
		p.Description = description
	}
	const q = `UPDATE projects SET name = $2, description = $3 WHERE id = $1 RETURNING id, name, description, owner_id, created_at`
	err = r.pool.QueryRow(ctx, q, id, p.Name, p.Description).Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *Repo) DeleteProject(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repo) ListTasks(ctx context.Context, projectID uuid.UUID, status *string, assignee *uuid.UUID, limit int, startingAfter, endingBefore *cursor.Page) ([]models.Task, int, bool, error) {
	baseWhere := `project_id = $1`
	args := []any{projectID}
	argPos := 2
	if status != nil {
		baseWhere += fmt.Sprintf(" AND status = $%d", argPos)
		args = append(args, *status)
		argPos++
	}
	if assignee != nil {
		baseWhere += fmt.Sprintf(" AND assignee_id = $%d", argPos)
		args = append(args, *assignee)
		argPos++
	}

	countQ := `SELECT COUNT(*) FROM tasks WHERE ` + baseWhere
	var total int
	if err := r.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, false, err
	}

	fetch := limit + 1
	var listQ string
	switch {
	case startingAfter != nil:
		listQ = `SELECT id, title, description, status, priority, project_id, assignee_id, creator_id, due_date::text, created_at, updated_at
FROM tasks WHERE ` + baseWhere + fmt.Sprintf(` AND (created_at, id) < ($%d::timestamptz, $%d::uuid)
ORDER BY created_at DESC, id DESC
LIMIT $%d`, argPos, argPos+1, argPos+2)
		args = append(args, startingAfter.CreatedAt, startingAfter.ID, fetch)
	case endingBefore != nil:
		listQ = `SELECT id, title, description, status, priority, project_id, assignee_id, creator_id, due_date::text, created_at, updated_at
FROM tasks WHERE ` + baseWhere + fmt.Sprintf(` AND (created_at, id) > ($%d::timestamptz, $%d::uuid)
ORDER BY created_at ASC, id ASC
LIMIT $%d`, argPos, argPos+1, argPos+2)
		args = append(args, endingBefore.CreatedAt, endingBefore.ID, fetch)
	default:
		listQ = `SELECT id, title, description, status, priority, project_id, assignee_id, creator_id, due_date::text, created_at, updated_at
FROM tasks WHERE ` + baseWhere + fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, argPos)
		args = append(args, fetch)
	}

	rows, err := r.pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, false, err
	}
	defer rows.Close()
	out, err := scanTaskRows(rows)
	if err != nil {
		return nil, 0, false, err
	}
	if endingBefore != nil {
		reverseTasks(out)
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return out, total, hasMore, nil
}

func scanTaskRows(rows pgx.Rows) ([]models.Task, error) {
	var out []models.Task
	for rows.Next() {
		var t models.Task
		var due *string
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.ProjectID, &t.AssigneeID, &t.CreatorID, &due, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		if due != nil && *due != "" {
			t.DueDate = due
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func reverseTasks(t []models.Task) {
	for i, j := 0, len(t)-1; i < j; i, j = i+1, j-1 {
		t[i], t[j] = t[j], t[i]
	}
}

// ListTasksForProject returns all tasks for a project (detail view; no pagination).
func (r *Repo) ListTasksForProject(ctx context.Context, projectID uuid.UUID) ([]models.Task, error) {
	const listQ = `SELECT id, title, description, status, priority, project_id, assignee_id, creator_id, due_date::text, created_at, updated_at
FROM tasks WHERE project_id = $1 ORDER BY created_at DESC, id DESC`
	rows, err := r.pool.Query(ctx, listQ, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks, err := scanTaskRows(rows)
	return tasks, err
}

func (r *Repo) CreateTask(ctx context.Context, projectID uuid.UUID, title string, description *string, priority string, assignee *uuid.UUID, due *string, creator uuid.UUID) (*models.Task, error) {
	const q = `
INSERT INTO tasks (title, description, status, priority, project_id, assignee_id, creator_id, due_date)
VALUES ($1, $2, 'todo', $3, $4, $5, $6, $7::date)
RETURNING id, title, description, status, priority, project_id, assignee_id, creator_id, due_date::text, created_at, updated_at`
	var t models.Task
	var dueScan *string
	err := r.pool.QueryRow(ctx, q, title, description, priority, projectID, assignee, creator, nullDate(due)).Scan(
		&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.ProjectID, &t.AssigneeID, &t.CreatorID, &dueScan, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if dueScan != nil && *dueScan != "" {
		t.DueDate = dueScan
	}
	return &t, nil
}

func nullDate(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

// TaskPatch carries optional updates. AssigneeSet true means assignee_id column is written
// (Assignee nil => set NULL).
type TaskPatch struct {
	Title       *string
	Description *string
	Status      *string
	Priority    *string
	AssigneeSet bool
	Assignee    *uuid.UUID
	DueSet      bool
	Due         *string
}

func (r *Repo) GetTask(ctx context.Context, id uuid.UUID) (*models.Task, error) {
	const q = `SELECT id, title, description, status, priority, project_id, assignee_id, creator_id, due_date::text, created_at, updated_at FROM tasks WHERE id = $1`
	var t models.Task
	var due *string
	err := r.pool.QueryRow(ctx, q, id).Scan(&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.ProjectID, &t.AssigneeID, &t.CreatorID, &due, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if due != nil && *due != "" {
		t.DueDate = due
	}
	return &t, nil
}

func (r *Repo) UpdateTask(ctx context.Context, id uuid.UUID, p TaskPatch) (*models.Task, error) {
	cur, err := r.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.Title != nil {
		cur.Title = *p.Title
	}
	if p.Description != nil {
		cur.Description = p.Description
	}
	if p.Status != nil {
		cur.Status = *p.Status
	}
	if p.Priority != nil {
		cur.Priority = *p.Priority
	}
	if p.AssigneeSet {
		cur.AssigneeID = p.Assignee
	}
	if p.DueSet {
		if p.Due == nil || *p.Due == "" {
			cur.DueDate = nil
		} else {
			cur.DueDate = p.Due
		}
	}
	const q = `
UPDATE tasks SET
  title = $2,
  description = $3,
  status = $4,
  priority = $5,
  assignee_id = $6,
  due_date = $7::date,
  updated_at = now()
WHERE id = $1
RETURNING id, title, description, status, priority, project_id, assignee_id, creator_id, due_date::text, created_at, updated_at`
	var dueArg any
	if cur.DueDate == nil {
		dueArg = nil
	} else {
		dueArg = *cur.DueDate
	}
	var t models.Task
	var dueScan *string
	err = r.pool.QueryRow(ctx, q, id, cur.Title, cur.Description, cur.Status, cur.Priority, cur.AssigneeID, dueArg).Scan(
		&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.ProjectID, &t.AssigneeID, &t.CreatorID, &dueScan, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if dueScan != nil && *dueScan != "" {
		t.DueDate = dueScan
	}
	return &t, nil
}

func (r *Repo) DeleteTask(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repo) TaskProjectOwnerOrCreator(ctx context.Context, taskID, userID uuid.UUID) (owner bool, creator bool, projectID uuid.UUID, err error) {
	const q = `
SELECT t.creator_id = $2, p.owner_id = $2, t.project_id
FROM tasks t
JOIN projects p ON p.id = t.project_id
WHERE t.id = $1`
	err = r.pool.QueryRow(ctx, q, taskID, userID).Scan(&creator, &owner, &projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, uuid.Nil, ErrNotFound
	}
	return owner, creator, projectID, err
}

type StatusCount struct {
	Status string
	Count  int
}

type AssigneeCount struct {
	AssigneeID *uuid.UUID
	Count      int
}

func (r *Repo) TaskStats(ctx context.Context, projectID uuid.UUID) (byStatus map[string]int, byAssignee map[string]int, err error) {
	byStatus = map[string]int{"todo": 0, "in_progress": 0, "done": 0}
	byAssignee = map[string]int{}

	rows, err := r.pool.Query(ctx, `SELECT status, COUNT(*) FROM tasks WHERE project_id = $1 GROUP BY status`, projectID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var c int
		if err := rows.Scan(&st, &c); err != nil {
			return nil, nil, err
		}
		byStatus[st] = c
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	rows2, err := r.pool.Query(ctx, `SELECT assignee_id, COUNT(*) FROM tasks WHERE project_id = $1 GROUP BY assignee_id`, projectID)
	if err != nil {
		return nil, nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var aid *uuid.UUID
		var c int
		if err := rows2.Scan(&aid, &c); err != nil {
			return nil, nil, err
		}
		if aid == nil {
			byAssignee["unassigned"] += c
		} else {
			byAssignee[aid.String()] = c
		}
	}
	return byStatus, byAssignee, rows2.Err()
}

func (r *Repo) ListProjectMembers(ctx context.Context, projectID uuid.UUID) ([]models.UserPublic, error) {
	const q = `
SELECT DISTINCT u.id, u.name, u.email FROM users u
WHERE u.id IN (SELECT owner_id FROM projects WHERE id = $1)
   OR u.id IN (SELECT assignee_id FROM tasks WHERE project_id = $1 AND assignee_id IS NOT NULL)
   OR u.id IN (SELECT creator_id FROM tasks WHERE project_id = $1)
ORDER BY u.name`
	rows, err := r.pool.Query(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.UserPublic
	for rows.Next() {
		var u models.UserPublic
		if err := rows.Scan(&u.ID, &u.Name, &u.Email); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
