package core

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type spendFixture struct {
	in             SpendInput
	now            time.Time
	contourUnionID int32
	savingsUnionID int32
	incomeReasonID int32
}

func newSpendFixture(t *testing.T, c *Core, pool *pgxpool.Pool) spendFixture {
	t.Helper()
	ctx := t.Context()

	setup := validSetupInput(t, c)
	now := time.Date(2026, 11, 26, 21, 30, 0, 0, time.UTC)
	err := c.Setup(ctx, setup, now)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	var f spendFixture
	f.now = now

	err = pool.QueryRow(ctx, `
		SELECT u.id FROM account_currency_unions u
		JOIN accounts a ON a.id = u.account_id
		WHERE a.title = 'TBC'
	`).Scan(&f.contourUnionID)
	if err != nil {
		t.Fatalf("read contour union: %v", err)
	}
	err = pool.QueryRow(ctx, `
		SELECT u.id FROM account_currency_unions u
		JOIN accounts a ON a.id = u.account_id
		WHERE a.is_savings
	`).Scan(&f.savingsUnionID)
	if err != nil {
		t.Fatalf("read savings union: %v", err)
	}

	var outcomeReasonID int32
	err = pool.QueryRow(ctx, `INSERT INTO payment_reasons (title, kind) VALUES ('Продукты', 'OUTCOME') RETURNING id`).Scan(&outcomeReasonID)
	if err != nil {
		t.Fatalf("create outcome reason: %v", err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO payment_reasons (title, kind) VALUES ('Зарплата', 'INCOME') RETURNING id`).Scan(&f.incomeReasonID)
	if err != nil {
		t.Fatalf("create income reason: %v", err)
	}

	f.in = SpendInput{
		AccountCurrencyUnionID: f.contourUnionID,
		Amount:                 1250,
		ReasonID:               outcomeReasonID,
		IdempotencyKey:         "key-1",
		AuthorID:               setup.AdminID,
	}
	return f
}

type storedOperation struct {
	opType       string
	reasonID     int32
	budgetSource *string
	comment      *string
	authorID     int32
	unionID      int32
	direction    string
	amount       int64
}

func readOperation(t *testing.T, pool *pgxpool.Pool, key string) storedOperation {
	t.Helper()

	var op storedOperation
	err := pool.QueryRow(t.Context(), `
		SELECT o.type::text, o.reason_id, o.budget_source::text, o.comment, o.author_id,
			e.account_currency_union_id, e.direction::text, e.amount
		FROM operations o
		JOIN entries e ON e.operation_id = o.id
		WHERE o.idempotency_key = $1
	`, key).Scan(&op.opType, &op.reasonID, &op.budgetSource, &op.comment, &op.authorID, &op.unionID, &op.direction, &op.amount)
	if err != nil {
		t.Fatalf("read operation %q: %v", key, err)
	}
	return op
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestSpend(t *testing.T) {
	tests := []struct {
		name        string
		modify      func(*SpendInput, spendFixture)
		wantSource  *string
		wantComment *string
		wantUnion   func(spendFixture) int32
	}{
		{
			name:       "weekly budget, blank comment stored as null",
			modify:     func(i *SpendInput, _ spendFixture) { i.Comment = "   " },
			wantSource: new("WEEK"),
			wantUnion:  func(f spendFixture) int32 { return f.contourUnionID },
		},
		{
			name:       "free budget",
			modify:     func(i *SpendInput, _ spendFixture) { i.IsFree = true },
			wantSource: new("FREE"),
			wantUnion:  func(f spendFixture) int32 { return f.contourUnionID },
		},
		{
			name: "outside contour with comment",
			modify: func(i *SpendInput, f spendFixture) {
				i.AccountCurrencyUnionID = f.savingsUnionID
				i.Comment = "  подарок  "
			},
			wantComment: new("подарок"),
			wantUnion:   func(f spendFixture) int32 { return f.savingsUnionID },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, pool := newTestCore(t)
			f := newSpendFixture(t, c, pool)
			in := f.in
			tt.modify(&in, f)

			err := c.Spend(t.Context(), in, f.now)
			if err != nil {
				t.Fatalf("spend: %v", err)
			}

			op := readOperation(t, pool, in.IdempotencyKey)
			if op.opType != "EXPENSE" || op.reasonID != in.ReasonID || op.authorID != in.AuthorID {
				t.Errorf("operation = (%s, reason %d, author %d), want (EXPENSE, reason %d, author %d)", op.opType, op.reasonID, op.authorID, in.ReasonID, in.AuthorID)
			}
			if deref(op.budgetSource) != deref(tt.wantSource) {
				t.Errorf("budget_source = %s, want %s", deref(op.budgetSource), deref(tt.wantSource))
			}
			if deref(op.comment) != deref(tt.wantComment) {
				t.Errorf("comment = %q, want %q", deref(op.comment), deref(tt.wantComment))
			}
			if want := tt.wantUnion(f); op.unionID != want || op.direction != "OUTCOME" || op.amount != in.Amount {
				t.Errorf("entry = (union %d, %s, %d), want (union %d, OUTCOME, %d)", op.unionID, op.direction, op.amount, want, in.Amount)
			}
		})
	}
}

func TestSpendDuplicate(t *testing.T) {
	c, pool := newTestCore(t)
	f := newSpendFixture(t, c, pool)
	ctx := t.Context()

	err := c.Spend(ctx, f.in, f.now)
	if err != nil {
		t.Fatalf("first spend: %v", err)
	}

	again := f.in
	again.Amount = 999
	err = c.Spend(ctx, again, f.now)
	if !errors.Is(err, ErrDuplicateSpend) {
		t.Fatalf("second spend err = %v, want ErrDuplicateSpend", err)
	}

	if n := count(t, pool, `SELECT count(*) FROM operations`); n != 1 {
		t.Errorf("operations = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM entries`); n != 1 {
		t.Errorf("entries = %d, want 1", n)
	}
	if op := readOperation(t, pool, f.in.IdempotencyKey); op.amount != f.in.Amount {
		t.Errorf("amount = %d, want first spend's %d", op.amount, f.in.Amount)
	}
}

func TestSpendInvalidInput(t *testing.T) {
	c, pool := newTestCore(t)
	f := newSpendFixture(t, c, pool)
	ctx := t.Context()

	var deletedReasonID int32
	err := pool.QueryRow(ctx, `INSERT INTO payment_reasons (title, kind, deleted_at) VALUES ('Старое', 'OUTCOME', now()) RETURNING id`).Scan(&deletedReasonID)
	if err != nil {
		t.Fatalf("create deleted reason: %v", err)
	}

	tests := []struct {
		name   string
		modify func(*SpendInput)
	}{
		{name: "zero amount", modify: func(i *SpendInput) { i.Amount = 0 }},
		{name: "negative amount", modify: func(i *SpendInput) { i.Amount = -1 }},
		{name: "unknown reason", modify: func(i *SpendInput) { i.ReasonID = -1 }},
		{name: "deleted reason", modify: func(i *SpendInput) { i.ReasonID = deletedReasonID }},
		{name: "income reason", modify: func(i *SpendInput) { i.ReasonID = f.incomeReasonID }},
		{name: "unknown union", modify: func(i *SpendInput) { i.AccountCurrencyUnionID = -1 }},
		{name: "free outside contour", modify: func(i *SpendInput) {
			i.AccountCurrencyUnionID = f.savingsUnionID
			i.IsFree = true
			i.Comment = "подарок"
		}},
		{name: "outside contour without comment", modify: func(i *SpendInput) {
			i.AccountCurrencyUnionID = f.savingsUnionID
			i.Comment = " \t "
		}},
	}
	for _, tt := range tests {
		in := f.in
		tt.modify(&in)
		err := c.Spend(ctx, in, f.now)
		if !errors.Is(err, ErrInvalidSpend) {
			t.Errorf("%s: err = %v, want ErrInvalidSpend", tt.name, err)
		}
	}

	_, err = pool.Exec(ctx, `UPDATE account_currency_unions SET deleted_at = now() WHERE id = $1`, f.contourUnionID)
	if err != nil {
		t.Fatalf("delete union: %v", err)
	}
	err = c.Spend(ctx, f.in, f.now)
	if !errors.Is(err, ErrInvalidSpend) {
		t.Errorf("deleted union: err = %v, want ErrInvalidSpend", err)
	}

	if n := count(t, pool, `SELECT count(*) FROM operations`); n != 0 {
		t.Errorf("invalid input must not create operations, got %d", n)
	}
}

func TestSpendDatabaseError(t *testing.T) {
	c, pool := newTestCore(t)
	f := newSpendFixture(t, c, pool)

	in := f.in
	in.AuthorID = -1
	err := c.Spend(t.Context(), in, f.now)
	if err == nil {
		t.Fatal("spend with unknown author must fail")
	}
	if errors.Is(err, ErrInvalidSpend) || errors.Is(err, ErrDuplicateSpend) {
		t.Fatalf("err = %v, want a database error", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM operations`); n != 0 {
		t.Errorf("operations = %d, want 0", n)
	}
}
