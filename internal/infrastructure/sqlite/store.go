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
	"gorm.io/gorm/clause"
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

// moveColumn brings what the column oldName of T's table holds under newName and leaves only newName. Both are there when
// an older Cajex opened the store again: a value under newName counts, and where there is none the older Cajex wrote the
// row under oldName. It does nothing without oldName, so it may run at every start. It belongs before the table's
// AutoMigrate, which would add newName empty and which makes the indexes again that dropping a column loses.
func moveColumn[T any](db *gorm.DB, oldName, newName string) error {
	table := new(T)
	if !db.Migrator().HasColumn(table, oldName) {
		return nil
	}
	if !db.Migrator().HasColumn(table, newName) {
		if err := db.Migrator().RenameColumn(table, oldName, newName); err != nil {
			return fmt.Errorf("rename column %s to %s: %w", oldName, newName, err)
		}
		return nil
	}
	err := db.Transaction(func(transaction *gorm.DB) error {
		withoutValue := transaction.Model(table).Where(clause.Eq{Column: clause.Column{Name: newName}})
		if err := withoutValue.UpdateColumn(newName, clause.Column{Name: oldName}).Error; err != nil {
			return err
		}
		return transaction.Migrator().DropColumn(table, oldName)
	})
	if err != nil {
		return fmt.Errorf("move column %s to %s: %w", oldName, newName, err)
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
