package database

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"

	"github.com/thalkz/trikount/migrations"
)

var db *sql.DB

func Setup() (func() error, error) {
	err := os.Mkdir("data", os.ModePerm)
	if err != nil && !os.IsExist(err) {
		return nil, fmt.Errorf("failed to create folder: %w", err)
	}

	db, err = sql.Open("sqlite3", "data/data.db")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	err = runAllMigrations()
	if err != nil {
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}

	return db.Close, nil
}

// Execute all migrations in order, by checking if the embedded migration script exists for each given version.
// For example, if the current user_version is 5, checks if 5.sql exists, and if so, execute it.
// Cyclic migrations are also detected and throw an error (happens if a migration does not update user_version).
func runAllMigrations() error {
	usedFilenames := make(map[string]bool)
	for {
		userVersion, err := getUserVersion()
		if err != nil {
			return fmt.Errorf("failed to get migration filename: %w", err)
		}
		log.Printf("INFO: Current database user_version is %v", userVersion)
		filename := fmt.Sprintf("%d.sql", userVersion)

		if usedFilenames[filename] {
			return fmt.Errorf("cyclic migration detected, does migrations/%s upgrade to a new user_version ?", filename)
		}
		usedFilenames[filename] = true

		contentBytes, err := fs.ReadFile(migrations.FS, filename)
		if errors.Is(err, fs.ErrNotExist) {
			log.Printf("INFO: Database migrations completed: migrations/%s does not exist\n", filename)
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read embedded migration %s: %w", filename, err)
		}

		log.Printf("INFO: Executing migration with file migrations/%s...", filename)
		err = runMigrationScript(string(contentBytes))
		if err != nil {
			return fmt.Errorf("failed to run migration migrations/%s: %w", filename, err)
		}
		log.Printf("INFO: Migration successful !")
	}
	return nil
}

func getUserVersion() (int, error) {
	row := db.QueryRow("PRAGMA user_version")
	var userVersion int
	err := row.Scan(&userVersion)
	if err != nil {
		return 0, fmt.Errorf("failed to read user_version: %w", err)
	}
	return userVersion, nil
}

func runMigrationScript(contentStr string) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.Exec(contentStr)
	if err != nil {
		return fmt.Errorf("failed to execute migration: %w", err)
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit migration: %w", err)
	}
	return nil
}
