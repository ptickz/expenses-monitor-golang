-- name: ListReasons :many
SELECT * FROM payment_reasons
WHERE kind = $1
AND deleted_at IS NULL
ORDER BY sort_order, id;

-- name: GetReason :one
SELECT * FROM payment_reasons
WHERE id = $1
AND deleted_at IS NULL;
