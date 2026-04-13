-- Idempotent seed. Ensures test@example.com has password123 (bcrypt cost 12) and demo data exists.
INSERT INTO users (id, name, email, password, created_at)
VALUES (
        'a0000000-0000-4000-8000-000000000001'::uuid,
        'Seed User',
        'test@example.com',
        $seed$$2a$12$GQGIW9cNpFO58W58Xmil5e8fDS.LY2l9NNfEN3v3Kw.2iJM97P30W$seed$,
        now()
    )
ON CONFLICT (email) DO UPDATE
SET password = EXCLUDED.password,
    name = EXCLUDED.name;

INSERT INTO projects (id, name, description, owner_id, created_at)
SELECT 'b0000000-0000-4000-8000-000000000001'::uuid,
       'Demo Project',
       'Seeded project for reviewers',
       u.id,
       now()
FROM users u
WHERE u.email = 'test@example.com'
ON CONFLICT (id) DO NOTHING;

INSERT INTO tasks (
        id,
        title,
        description,
        status,
        priority,
        project_id,
        assignee_id,
        creator_id,
        due_date,
        created_at,
        updated_at
    )
SELECT 'c0000000-0000-4000-8000-000000000001'::uuid,
       'Backlog item',
       'Todo task',
       'todo',
       'low',
       p.id,
       NULL,
       u.id,
       CURRENT_DATE + 7,
       now(),
       now()
FROM users u
JOIN projects p ON p.id = 'b0000000-0000-4000-8000-000000000001'::uuid
WHERE u.email = 'test@example.com'
ON CONFLICT (id) DO NOTHING;

INSERT INTO tasks (
        id,
        title,
        description,
        status,
        priority,
        project_id,
        assignee_id,
        creator_id,
        due_date,
        created_at,
        updated_at
    )
SELECT 'c0000000-0000-4000-8000-000000000002'::uuid,
       'Active work',
       'In progress',
       'in_progress',
       'medium',
       p.id,
       u.id,
       u.id,
       CURRENT_DATE + 3,
       now(),
       now()
FROM users u
JOIN projects p ON p.id = 'b0000000-0000-4000-8000-000000000001'::uuid
WHERE u.email = 'test@example.com'
ON CONFLICT (id) DO NOTHING;

INSERT INTO tasks (
        id,
        title,
        description,
        status,
        priority,
        project_id,
        assignee_id,
        creator_id,
        due_date,
        created_at,
        updated_at
    )
SELECT 'c0000000-0000-4000-8000-000000000003'::uuid,
       'Shipped feature',
       'Done',
       'done',
       'high',
       p.id,
       u.id,
       u.id,
       CURRENT_DATE - 1,
       now(),
       now()
FROM users u
JOIN projects p ON p.id = 'b0000000-0000-4000-8000-000000000001'::uuid
WHERE u.email = 'test@example.com'
ON CONFLICT (id) DO NOTHING;
