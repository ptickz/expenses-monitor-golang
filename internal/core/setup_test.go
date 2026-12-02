package core

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ptickz/expenses-monitor-golang/internal/period"
	"github.com/ptickz/expenses-monitor-golang/internal/store"
	"github.com/ptickz/expenses-monitor-golang/internal/store/db"
	"github.com/ptickz/expenses-monitor-golang/internal/store/storetest"
)

func newTestCore(t *testing.T) (*Core, *pgxpool.Pool) {
	t.Helper()

	pool := storetest.Pool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return New(logger, store.New(pool)), pool
}

func validSetupInput(t *testing.T, c *Core) SetupInput {
	t.Helper()

	admin, err := c.st.Queries().UpsertUser(t.Context(), db.UpsertUserParams{
		Source:     db.UserSourceTELEGRAM,
		ExternalID: "1",
		Name:       "admin",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	gel, err := c.st.Queries().GetCurrencyByCode(t.Context(), "GEL")
	if err != nil {
		t.Fatalf("get GEL: %v", err)
	}

	return SetupInput{
		AdminID:      admin.ID,
		CurrencyID:   gel.ID,
		AccountTitle: "  TBC  ",
		StartDay:     10,
		WeekMode:     period.CalendarWeeks,
		TimeZone:     "Asia/Tbilisi",
		WeeklyAmount: 25000,
	}
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()

	var n int
	err := pool.QueryRow(t.Context(), query, args...).Scan(&n)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestSetup(t *testing.T) {
	c, pool := newTestCore(t)
	ctx := t.Context()
	in := validSetupInput(t, c)
	// 2026-11-26 21:30 UTC is already 2026-11-27 in Tbilisi (UTC+4).
	now := time.Date(2026, 11, 26, 21, 30, 0, 0, time.UTC)

	err := c.Setup(ctx, in, now)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	configured, err := c.Configured(ctx)
	if err != nil {
		t.Fatalf("configured: %v", err)
	}
	if !configured {
		t.Fatal("bot must be configured after setup")
	}

	var active bool
	err = pool.QueryRow(ctx, `SELECT active FROM currencies WHERE id = $1`, in.CurrencyID).Scan(&active)
	if err != nil {
		t.Fatalf("read currency: %v", err)
	}
	if !active {
		t.Error("currency must be activated")
	}

	if n := count(t, pool, `SELECT count(*) FROM accounts WHERE is_savings AND title = $1`, SavingsAccountName); n != 1 {
		t.Errorf("savings accounts = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM accounts WHERE NOT is_savings AND title = 'TBC'`); n != 1 {
		t.Errorf("trimmed account TBC = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM account_currency_unions WHERE currency_id = $1`, in.CurrencyID); n != 2 {
		t.Errorf("unions = %d, want 2 (savings and TBC)", n)
	}

	var (
		startDay      int32
		weekMode      string
		timeZone      string
		effectiveFrom time.Time
		contourTitle  string
	)
	err = pool.QueryRow(ctx, `
		SELECT ps.start_day, ps.week_mode, ps.time_zone, ps.effective_from, a.title
		FROM period_settings ps
		JOIN period_settings_unions psu ON psu.period_settings_id = ps.id
		JOIN account_currency_unions u ON u.id = psu.union_id
		JOIN accounts a ON a.id = u.account_id
	`).Scan(&startDay, &weekMode, &timeZone, &effectiveFrom, &contourTitle)
	if err != nil {
		t.Fatalf("read period settings: %v", err)
	}
	if startDay != 10 || weekMode != string(period.CalendarWeeks) || timeZone != "Asia/Tbilisi" {
		t.Errorf("period settings = (%d, %s, %s), want (10, %s, Asia/Tbilisi)", startDay, weekMode, timeZone, period.CalendarWeeks)
	}
	tbilisi, err := time.LoadLocation("Asia/Tbilisi")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	if want := time.Date(2026, 11, 27, 0, 0, 0, 0, tbilisi); !effectiveFrom.Equal(want) {
		t.Errorf("effective_from = %s, want %s (local midnight in the chosen zone)", effectiveFrom, want)
	}
	if contourTitle != "TBC" {
		t.Errorf("budget contour = %q, want only TBC", contourTitle)
	}
	if n := count(t, pool, `SELECT count(*) FROM period_settings_unions`); n != 1 {
		t.Errorf("contour unions = %d, want 1", n)
	}

	var (
		weekly      int64
		budgetSince time.Time
	)
	err = pool.QueryRow(ctx, `SELECT weekly_amount, effective_from FROM budget_settings`).Scan(&weekly, &budgetSince)
	if err != nil {
		t.Fatalf("read budget settings: %v", err)
	}
	if weekly != 25000 {
		t.Errorf("weekly_amount = %d, want 25000", weekly)
	}
	if !budgetSince.Equal(now) {
		t.Errorf("budget effective_from = %s, want %s", budgetSince, now)
	}
}

func TestSetupTwice(t *testing.T) {
	c, pool := newTestCore(t)
	ctx := t.Context()
	in := validSetupInput(t, c)
	now := time.Now()

	err := c.Setup(ctx, in, now)
	if err != nil {
		t.Fatalf("first setup: %v", err)
	}

	in.AccountTitle = "Revolut"
	err = c.Setup(ctx, in, now)
	if !errors.Is(err, ErrAlreadyConfigured) {
		t.Fatalf("second setup err = %v, want ErrAlreadyConfigured", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM accounts WHERE title = 'Revolut'`); n != 0 {
		t.Errorf("second setup must not create accounts, got %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM period_settings`); n != 1 {
		t.Errorf("period settings = %d, want 1", n)
	}
}

func TestSetupRollback(t *testing.T) {
	c, pool := newTestCore(t)
	ctx := t.Context()
	in := validSetupInput(t, c)
	// No such currency: the savings account is inserted, then the union
	// insert fails on the foreign key and the whole transaction must roll back.
	in.CurrencyID = -1

	err := c.Setup(ctx, in, time.Now())
	if err == nil {
		t.Fatal("setup with unknown currency must fail")
	}
	if errors.Is(err, ErrInvalidSetup) || errors.Is(err, ErrAlreadyConfigured) {
		t.Fatalf("err = %v, want a database error", err)
	}

	for _, table := range []string{"accounts", "account_currency_unions", "period_settings", "period_settings_unions", "budget_settings"} {
		if n := count(t, pool, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s has %d rows after rollback, want 0", table, n)
		}
	}
}

func TestSetupInvalidInput(t *testing.T) {
	c, pool := newTestCore(t)
	ctx := t.Context()

	tests := []struct {
		name   string
		modify func(*SetupInput)
	}{
		{name: "start day 0", modify: func(i *SetupInput) { i.StartDay = 0 }},
		{name: "start day 32", modify: func(i *SetupInput) { i.StartDay = 32 }},
		{name: "unknown week mode", modify: func(i *SetupInput) { i.WeekMode = "MONTHLY" }},
		{name: "empty time zone", modify: func(i *SetupInput) { i.TimeZone = "" }},
		{name: "local time zone", modify: func(i *SetupInput) { i.TimeZone = "Local" }},
		{name: "unknown time zone", modify: func(i *SetupInput) { i.TimeZone = "Mars/Olympus" }},
		{name: "negative amount", modify: func(i *SetupInput) { i.WeeklyAmount = -1 }},
		{name: "empty account", modify: func(i *SetupInput) { i.AccountTitle = "   " }},
		{name: "savings account title", modify: func(i *SetupInput) { i.AccountTitle = "сберегательный" }},
	}
	base := validSetupInput(t, c)
	for _, tt := range tests {
		in := base
		tt.modify(&in)
		err := c.Setup(ctx, in, time.Now())
		if !errors.Is(err, ErrInvalidSetup) {
			t.Errorf("%s: err = %v, want ErrInvalidSetup", tt.name, err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM accounts`); n != 0 {
		t.Errorf("invalid input must not touch the database, got %d accounts", n)
	}
}
