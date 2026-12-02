package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ptickz/expenses-monitor-golang/internal/store/db"
)

const operationType = db.OperationTypeEXPENSE
const entryDirection = db.DirectionOUTCOME

var (
	ErrInvalidSpend   = errors.New("invalid spend input")
	ErrDuplicateSpend = errors.New("duplicate spend")
)

type SpendInput struct {
	AccountCurrencyUnionID int32
	Amount                 int64
	IsFree                 bool
	ReasonID               int32
	Comment                string
	IdempotencyKey         string
	AuthorID               int32
}

func (c *Core) Spend(ctx context.Context, in SpendInput, now time.Time) error {
	if in.Amount <= 0 {
		return fmt.Errorf("%w: unexpected amount: %d", ErrInvalidSpend, in.Amount)
	}

	reason, err := c.st.Queries().GetReason(ctx, in.ReasonID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: reason does not exist: %d", ErrInvalidSpend, in.ReasonID)
		}
		return err
	}
	if reason.Kind != entryDirection {
		return fmt.Errorf("%w: unexpected reason kind: %v", ErrInvalidSpend, reason.Kind)
	}

	check, err := c.st.Queries().UnionInContour(ctx, db.UnionInContourParams{
		ID:            in.AccountCurrencyUnionID,
		EffectiveFrom: now,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: union does not exist: %d", ErrInvalidSpend, in.AccountCurrencyUnionID)
		}
		return err
	}

	commentTrimmed := strings.TrimSpace(in.Comment)
	var comment *string
	if commentTrimmed != "" {
		comment = &commentTrimmed
	}

	if !check {
		if in.IsFree {
			return fmt.Errorf("%w: account not in contour: %d", ErrInvalidSpend, in.AccountCurrencyUnionID)
		}
		if comment == nil {
			return fmt.Errorf("%w: missing comment for non-budget expense", ErrInvalidSpend)
		}
	}

	var budgetSource *db.BudgetSource
	switch {
	case check && !in.IsFree:
		budgetSource = new(db.BudgetSourceWEEK)
	case check && in.IsFree:
		budgetSource = new(db.BudgetSourceFREE)
	}

	return c.st.InTx(ctx, func(q *db.Queries) error {
		id, err := q.CreateOperation(ctx, db.CreateOperationParams{
			IdempotencyKey: in.IdempotencyKey,
			Type:           operationType,
			ReasonID:       &reason.ID,
			BudgetSource:   budgetSource,
			CountryID:      nil,
			Comment:        comment,
			AuthorID:       in.AuthorID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrDuplicateSpend
			}
			return err
		}

		return q.CreateEntry(ctx, db.CreateEntryParams{
			OperationID:            id,
			Direction:              entryDirection,
			AccountCurrencyUnionID: in.AccountCurrencyUnionID,
			Amount:                 in.Amount,
		})
	})
}
