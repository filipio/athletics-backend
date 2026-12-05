package config

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"gorm.io/gorm"
)

// wrapper around river.Client so it is easier to insert jobs with gorm transactions
type InsertWorkerClient struct {
	*river.Client[*sql.Tx]
}

// InsertTx enqueues a job within the gorm transaction tx, so the job only runs if the transaction commits
func (c *InsertWorkerClient) InsertTx(ctx context.Context, tx *gorm.DB, args river.JobArgs) (*rivertype.JobInsertResult, error) {
	sqlTx, ok := tx.Statement.ConnPool.(*sql.Tx)
	if !ok {
		return nil, errors.New("InsertTx must be called inside a transaction")
	}
	return c.Client.InsertTx(ctx, sqlTx, args, nil)
}

type WorkersClients struct {
	InsertClient    *InsertWorkerClient
	executionClient *river.Client[pgx.Tx]
}

func (c *WorkersClients) Shutdown(ctx context.Context) error {
	return c.executionClient.Stop(ctx)
}

var workersClientsInstance *WorkersClients
var workersOnce sync.Once

func SetupWorkersClient(ctx context.Context, db *gorm.DB, appWorkers *river.Workers) *WorkersClients {

	workersOnce.Do(func() {
		dbExecutionPool, err := pgxpool.New(ctx, os.Getenv("DB_URL"))
		if err != nil {
			slog.Error("error creating database pool for river: ", "error", err)
			os.Exit(1)
		}
		executionClient, err := river.NewClient(riverpgxv5.New(dbExecutionPool), &river.Config{
			Queues: map[string]river.QueueConfig{
				river.QueueDefault: {MaxWorkers: 100},
			},
			Workers: appWorkers,
		})
		if err != nil {
			slog.Error("error creating river execution client: ", "error", err)
			os.Exit(1)
		}

		gormSqlDb, err := db.DB()
		if err != nil {
			slog.Error("error getting sql db from gorm: ", "error", err)
			os.Exit(1)
		}
		gormRiverClient, err := river.NewClient(riverdatabasesql.New(gormSqlDb), &river.Config{
			Workers: appWorkers,
		})
		if err != nil {
			slog.Error("error creating river insert client: ", "error", err)
			os.Exit(1)
		}

		// starting workers goroutines to listen for jobs
		if err := executionClient.Start(ctx); err != nil {
			slog.Error("error starting river execution client: ", "error", err)
			os.Exit(1)
		}

		insertClient := &InsertWorkerClient{gormRiverClient}

		workersClientsInstance = &WorkersClients{
			InsertClient:    insertClient,
			executionClient: executionClient,
		}
	})

	return workersClientsInstance
}
