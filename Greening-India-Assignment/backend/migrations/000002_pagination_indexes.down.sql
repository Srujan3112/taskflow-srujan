DROP INDEX IF EXISTS idx_projects_owner_created_at_id;
DROP INDEX IF EXISTS idx_projects_created_at_id;
DROP INDEX IF EXISTS idx_tasks_creator_id;
DROP INDEX IF EXISTS idx_tasks_project_status_created_at_id;
DROP INDEX IF EXISTS idx_tasks_project_created_at_id;

CREATE INDEX idx_projects_owner_id ON projects (owner_id);

CREATE INDEX idx_tasks_project_id ON tasks (project_id);

CREATE INDEX idx_tasks_project_status ON tasks (project_id, status);
