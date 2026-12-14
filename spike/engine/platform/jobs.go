package platform

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// JobSchema is where the queue's own tables live. They carry no company_id and
// have no RLS; isolation for job handlers comes from calling InTx with the
// company id carried in the job arguments.
const JobSchema = "river"

// EnqueueTx inserts a job inside the caller's business transaction, so the job
// exists if and only if the transaction commits.
func EnqueueTx[T river.JobArgs](ctx context.Context, client *river.Client[pgx.Tx], tx Tx, args T) error {
	_, err := client.InsertTx(ctx, rawTx(tx), args, nil)
	return err
}
