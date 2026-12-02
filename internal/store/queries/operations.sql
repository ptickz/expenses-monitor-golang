-- name: CreateOperation :one
INSERT INTO operations (idempotency_key, type, reason_id, budget_source, country_id, comment, author_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (idempotency_key) DO NOTHING
RETURNING id;

