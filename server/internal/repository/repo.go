package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

// DBTX abstracts pgxpool.Pool and pgx.Tx so Repo works in both contexts.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repo struct {
	db DBTX
}

func New(db DBTX) *Repo {
	return &Repo{db: db}
}

// WithTx returns a new Repo that executes queries within the given transaction.
func (r *Repo) WithTx(tx pgx.Tx) *Repo {
	return &Repo{db: tx}
}

// Pool returns the underlying pool, useful for acquiring connections (LISTEN/NOTIFY).
// Panics if the underlying DBTX is not a pool.
func (r *Repo) Pool() *pgxpool.Pool {
	return r.db.(*pgxpool.Pool)
}
