package core

import (
	"context"
	"time"

	"github.com/ptickz/expenses-monitor-golang/internal/store/db"
)

type SpendInput struct{}

func (c *Core) Spend(ctx context.Context, in SpendInput, now time.Time) error {
	return c.st.InTx(ctx, func(q *db.Queries) error {
		id, err := q.CreateOperation(ctx, db.CreateOperationParams{})
		if err != nil {
			return nil
		}

		err = q.CreateEntry(ctx, db.CreateEntryParams{
			OperationID: id,
		})
		if err != nil {
			return err
		}

		return nil
	})
}
