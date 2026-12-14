package postgres

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

type Shop struct {
	pg *pgxpool.Pool
}

func NewShop(pg *pgxpool.Pool) *Shop {
	return &Shop{pg: pg}
}

// var _ shop.Repository = (*Shop)(nil)

// resetDatabaseState is used only in tests.
func (s *Shop) resetDatabaseState() {
	// Stub implementation - do nothing in production
}
