-- +goose Up
ALTER TABLE "period_settings"
    ALTER COLUMN "effective_from" TYPE TIMESTAMPTZ
    USING "effective_from"::timestamp AT TIME ZONE "time_zone";

-- +goose Down
ALTER TABLE "period_settings"
    ALTER COLUMN "effective_from" TYPE DATE
    USING ("effective_from" AT TIME ZONE "time_zone")::date;
