# expenses-monitor-golang

A Telegram bot for a shared household budget, written in Go.
It is a from-scratch rewrite of my TypeScript bot
[expenses-monitor](https://github.com/ptickz/expenses-monitor), with a reworked budget model.

**Status: in development.** The admin can already set up the bot from a direct chat.
Recording expenses is in progress; budget weeks and plans come next.

## How it works

- The family uses the bot in a group chat. The admin manages it in a direct chat with the bot.
- Input goes step by step through button keyboards rather than one-line commands, so nothing
  has to be typed in a fixed format.
- Money is multi-currency: accounts per country and currency, amounts stored as integers in
  minor units (ISO 4217, plus BTC, ETH and USDT).
- The budget runs in periods split into budget weeks, in the household's own time zone.

## Stack

Go · PostgreSQL 16 · [pgx](https://github.com/jackc/pgx) · [sqlc](https://sqlc.dev) ·
[goose](https://github.com/pressly/goose) · [go-telegram/bot](https://github.com/go-telegram/bot) ·
`log/slog` · Docker Compose

## Layout

| Package | Role |
|---|---|
| `internal/core` | use cases; knows nothing about Telegram or HTTP |
| `internal/budget`, `internal/period`, `internal/money` | budget rules, periods and weeks, money arithmetic |
| `internal/store` | PostgreSQL: sqlc queries, transactions, DB errors mapped to domain errors |
| `internal/transport/telegram` | update dispatcher, step-by-step drafts, middleware |
| `internal/config`, `internal/logctx` | environment config, request-scoped structured logs |
| `migrations` | goose migrations |

The core is shared by transports: Telegram today, a REST API later.

## Running locally

Requires Go 1.27 and Docker.

```sh
make install-deps        # golangci-lint, govulncheck, goose, sqlc into bin/
docker compose up -d     # PostgreSQL on 127.0.0.1:5432
make migrate-up
go run .
```

Configuration comes from the environment or a `.env` file:

| Variable | Meaning |
|---|---|
| `TELEGRAM_BOT_TOKEN` | bot token from @BotFather |
| `ADMIN_TELEGRAM_ID` | Telegram user ID of the first admin |
| `GROUP_CHAT_ID` | the group chat the bot serves |
| `DB_DSN` | PostgreSQL connection string |
| `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` | for Docker Compose |
| `GOOSE_DRIVER`, `GOOSE_DBSTRING`, `GOOSE_MIGRATION_DIR` | for migrations |
| `TEST_DB_DSN` | separate database for integration tests |
| `LOG_LEVEL`, `LOG_FORMAT` | optional: `info` by default, `text` or `json` |

## Checks

```sh
make test    # creates the test database if needed, runs tests with -race
make lint    # gofmt, sqlc diff, golangci-lint, go vet, govulncheck
make build   # lint + test + build into bin/
```
