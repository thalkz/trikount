package database

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/thalkz/trikount/models"
)

func CreateProject(id, name string, createdAt time.Time) error {
	_, err := db.Exec(`INSERT INTO projects (id, name, created_at) values($1, $2, $3)`, id, name, createdAt.Format(time.UnixDate))
	if err != nil {
		return fmt.Errorf("failed to insert project: %w", err)
	}
	return nil
}

func DeleteProject(id string) error {
	if _, err := db.Exec(`DELETE FROM push_subscriptions WHERE project_id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete project push subscriptions: %w", err)
	}
	_, err := db.Exec(`DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete project: %w", err)
	}
	return nil
}

func CheckExists(id string) (bool, error) {
	var existingId string
	err := db.QueryRow(`SELECT id FROM projects WHERE id = $1`, id).Scan(&existingId)
	if err == sql.ErrNoRows {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("failed to check project exists: %w", err)
	}
	return true, nil
}

func GetProject(id string) (*models.Project, error) {
	row := db.QueryRow(`SELECT id, name, created_at FROM projects WHERE id = $1`, id)
	var project models.Project
	var createdAtStr string
	err := row.Scan(&project.Id, &project.Name, &createdAtStr)
	if err != nil {
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	project.CreatedAt, err = time.Parse(time.UnixDate, createdAtStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse time: %w", err)
	}

	return &project, nil
}

func RenameProject(projectId string, name string) error {
	_, err := db.Exec(`UPDATE projects SET name = $1 WHERE id = $2`, name, projectId)
	if err != nil {
		return fmt.Errorf("failed to rename project: %w", err)
	}
	return nil
}

func GetProjects(ids []string) ([]*models.Project, error) {
	placeholders := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}

	projects := make([]*models.Project, 0)
	if len(args) == 0 {
		return projects, nil
	}

	stmt := fmt.Sprintf(`SELECT id, name, created_at FROM projects WHERE id IN (%s)`, strings.Join(placeholders, ","))
	rows, err := db.Query(stmt, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to scan projects: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var project models.Project
		var createdAtStr string
		err := rows.Scan(&project.Id, &project.Name, &createdAtStr)
		if err != nil {
			return nil, fmt.Errorf("failed to get project: %w", err)
		}
		project.CreatedAt, err = time.Parse(time.UnixDate, createdAtStr)
		if err != nil {
			return nil, fmt.Errorf("failed to parse time: %w", err)
		}
		projects = append(projects, &project)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate projects: %w", err)
	}

	return projects, nil
}
