-- name: CreateEntry :exec
INSERT INTO entries (operation_id, account_currency_union_id, direction, amount)
VALUES ($1, $2, $3, $4);

