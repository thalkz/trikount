package database

import (
	"database/sql"
	"fmt"
	"log"
	"os"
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

// Execute all migrations in order, by checking if the migration script exists for each given version.
// For example, if the current user_version is 5, checks if 5.sql exists, and if so, execute it.
// Cyclic migrations are also detected and throw an error (happens if a migration does not update user_version)
func runAllMigrations() error {
	usedFilenames := make(map[string]bool)
	for {
		userVersion, err := getUserVersion()
		if err != nil {
			return fmt.Errorf("failed to get migration filename: %w", err)
		}
		log.Printf("INFO: Current database user_version is %v", userVersion)
		filename := fmt.Sprintf("migrations/%v.sql", userVersion)

		if usedFilenames[filename] {
			return fmt.Errorf("cyclic migration detected, does %s upgrade to a new user_version ?", filename)
		}
		usedFilenames[filename] = true

		hasMigration := fileExists(filename)
		if !hasMigration {
			log.Printf("INFO: Database migrations completed: %s does not exists\n", filename)
			break
		}

		log.Printf("INFO: Executing migration with file %s...", filename)
		err = runMigrationScript(filename)
		if err != nil {
			return fmt.Errorf("failed to run migration %s: %w", filename, err)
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

func fileExists(filename string) bool {
	_, err := os.Stat(filename)
	return err == nil
}

func runMigrationScript(filename string) error {
	contentBytes, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read migration file: %w", err)
	}
	contentStr := string(contentBytes)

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
