-- name: CreateUnion :one
INSERT INTO account_currency_unions (account_id, currency_id)
VALUES ($1, $2)
RETURNING *;

-- name: EnsureUnion :exec
INSERT INTO account_currency_unions (account_id, currency_id)
VALUES ($1, $2)
ON CONFLICT (account_id, currency_id) DO NOTHING;

-- name: ListSpendUnions :many
SELECT acu.id, a.id AS account_id, a.title, a.is_savings, c.id AS currency_id, c.code, c.minor_units,
    EXISTS (
        SELECT 1 FROM period_settings_unions psu
        WHERE psu.union_id = acu.id AND psu.period_settings_id = (
              SELECT id FROM period_settings
              WHERE effective_from <= $1
              ORDER BY effective_from DESC, id DESC
              LIMIT 1
          )
    ) AS in_contour
FROM account_currency_unions acu
JOIN currencies c ON c.id = acu.currency_id
JOIN accounts a ON a.id = acu.account_id
WHERE acu.deleted_at IS NULL AND a.deleted_at IS NULL
ORDER BY in_contour DESC, a.is_savings, a.title, c.code;

-- name: UnionInContour :one
SELECT EXISTS (
    SELECT 1 FROM period_settings_unions psu
    WHERE psu.union_id = acu.id AND psu.period_settings_id = (
        SELECT id FROM period_settings
        WHERE effective_from <= $2
        ORDER BY effective_from DESC, id DESC
        LIMIT 1
    )
) AS in_contour
FROM account_currency_unions acu
JOIN accounts a ON a.id = acu.account_id
WHERE acu.id = $1 AND acu.deleted_at IS NULL AND a.deleted_at IS NULL;
