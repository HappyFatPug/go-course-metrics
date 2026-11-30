package database

import (
	"errors"
	"fmt"
	"syscall"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

type PGErrorClassification int

const (
	NonRetriable PGErrorClassification = iota
	Retriable
)

type PostgresErrorClassifier struct{}

func NewPostgresErrorClassifier() *PostgresErrorClassifier {
	return &PostgresErrorClassifier{}
}

func (c *PostgresErrorClassifier) Classify(err error) PGErrorClassification {
	if err == nil {
		return NonRetriable
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		fmt.Println("ERROR IS!")
		return ClassifyPgError(pgErr)
	} else if errors.Is(err, syscall.ECONNREFUSED) {
		return Retriable
	}

	fmt.Println("ERROR IS NOT!")
	return NonRetriable
}

func ClassifyPgError(pgErr *pgconn.PgError) PGErrorClassification {
	if pgerrcode.IsConnectionException(pgErr.Code) {
		return Retriable
	}
	return NonRetriable
}
