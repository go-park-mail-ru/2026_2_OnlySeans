package postgres

import (
	"database/sql"
	"errors"
	"fmt"
)

type CleanupError struct {
	Operation string
	Cause     error
}

func (e *CleanupError) Error() string {
	return fmt.Sprintf("%s: %v", e.Operation, e.Cause)
}

func (e *CleanupError) Unwrap() error {
	return e.Cause
}

func Rollback(tx *sql.Tx, operationErr *error) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		*operationErr = errors.Join(*operationErr, &CleanupError{
			Operation: "rollback transaction",
			Cause:     err,
		})
	}
}

func CloseRows(rows *sql.Rows, operationErr *error) {
	if err := rows.Close(); err != nil {
		*operationErr = errors.Join(*operationErr, &CleanupError{
			Operation: "close rows",
			Cause:     err,
		})
	}
}
