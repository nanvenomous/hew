-- name: CreatePlan :one
INSERT INTO plans (name, content, workspace)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetPlan :one
SELECT * FROM plans WHERE id = $1;

-- name: ListPlansByWorkspace :many
SELECT id, name, created_at FROM plans
WHERE workspace = $1
ORDER BY created_at DESC;

-- name: CreateBuild :one
INSERT INTO builds (plan_id, workflow_id, run_id, status)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetBuildByPlanID :one
SELECT * FROM builds WHERE plan_id = $1 ORDER BY created_at DESC LIMIT 1;

-- name: UpdateBuildStatus :exec
UPDATE builds SET status = $2 WHERE id = $1;
