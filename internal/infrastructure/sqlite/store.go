// Package sqlite opens the GORM record store.
package sqlite

import (
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const slowQueryThreshold = 200 * time.Millisecond

// ErrEmptyIdentifier refuses a lookup by an empty identifier: no record has one, and a filter on it must never widen
// into "every record".
var ErrEmptyIdentifier = errors.New("record store: an empty identifier names no record")

// Open opens the record store at dsn and verifies it answers, so the file exists on return.
// The pool is limited to one connection, which is required for file::memory: and harmless for files.
func Open(dsn string) (*gorm.DB, error) {
	// A lookup that finds nothing is an ordinary answer, not an error worth a log line; real failures and slow queries
	// are still reported.
	queryLogger := logger.New(log.New(os.Stderr, "\r\n", log.LstdFlags), logger.Config{
		SlowThreshold: slowQueryThreshold, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true,
	})
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: queryLogger})
	if err != nil {
		return nil, fmt.Errorf("open record store %q: %w", dsn, err)
	}
	connection, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("open record store %q: %w", dsn, err)
	}
	connection.SetMaxOpenConns(1)
	if err := connection.Ping(); err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("open record store %q: %w", dsn, err)
	}
	return db, nil
}

// renameColumn gives a column of T's table its present name and keeps what is in it. It does nothing when the old column
// is not there or the new one is already, so it may run at every start; it belongs before the table's AutoMigrate, which
// would add the new column empty.
func renameColumn[T any](db *gorm.DB, oldName, newName string) error {
	table := new(T)
	if !db.Migrator().HasColumn(table, oldName) || db.Migrator().HasColumn(table, newName) {
		return nil
	}
	if err := db.Migrator().RenameColumn(table, oldName, newName); err != nil {
		return fmt.Errorf("rename column %s to %s: %w", oldName, newName, err)
	}
	return nil
}

// find returns the first record of the query, or notFound when it has none.
func find[T any](query *gorm.DB, notFound error) (*T, error) {
	record := new(T)
	err := query.First(record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	return record, nil
}
