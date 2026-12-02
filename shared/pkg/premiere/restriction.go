// Package premiere identifies writes that precede a film's first known release.
package premiere

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var ErrUnreleased = errors.New("film has not premiered")

// IsConstraint reports only violations of the premiere rule.
func IsConstraint(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == "film_premiere_required"
}
