-- Keyset pagination + visibility: composites match ORDER BY (created_at DESC, id DESC)
-- and common filters. Single-column indexes on leading prefixes are superseded.

DROP INDEX IF EXISTS idx_tasks_project_id;
DROP INDEX IF EXISTS idx_tasks_project_status;
DROP INDEX IF EXISTS idx_projects_owner_id;

CREATE INDEX idx_tasks_project_created_at_id ON tasks (project_id, created_at DESC, id DESC);

CREATE INDEX idx_tasks_project_status_created_at_id ON tasks (project_id, status, created_at DESC, id DESC);

CREATE INDEX idx_tasks_creator_id ON tasks (creator_id);

CREATE INDEX idx_projects_created_at_id ON projects (created_at DESC, id DESC);

CREATE INDEX idx_projects_owner_created_at_id ON projects (owner_id, created_at DESC, id DESC);
