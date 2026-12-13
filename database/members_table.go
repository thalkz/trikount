package database

import (
	"fmt"

	"github.com/thalkz/trikount/models"
)

func AddMember(projectId string, name string) error {
	_, err := db.Exec(`INSERT INTO members (name, project_id) values($1, $2)`, name, projectId)
	if err != nil {
		return fmt.Errorf("failed to insert member in project %v (name=%v): %w", projectId, name, err)
	}
	return nil
}

func RemoveMember(projectId string, id int) error {
	isActive, err := isMemberActive(id)
	if err != nil {
		return fmt.Errorf("failed to check if member %v is active: %w", id, err)
	}
	if isActive {
		return fmt.Errorf("failed to remove member with id = %v: member is part of one or more expenses", id)
	}

	_, err = db.Exec(`DELETE FROM members WHERE project_id = $1 AND id = $2`, projectId, id)
	if err != nil {
		return fmt.Errorf("failed to remove member in project %v (id=%v): %w", projectId, id, err)
	}

	return nil
}

func isMemberActive(userId int) (bool, error) {
	var isActive bool
	err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM spent_by WHERE member_id = $1) OR EXISTS(SELECT 1 FROM expenses WHERE paid_by = $1)`, userId).Scan(&isActive)
	if err != nil {
		return true, err
	}
	return isActive, nil
}

func GetMembers(projectId string) ([]*models.Member, error) {
	rows, err := db.Query(`SELECT id, name FROM members WHERE project_id = $1`, projectId)
	if err != nil {
		return nil, fmt.Errorf("failed to get members in project %v: %w", projectId, err)
	}
	defer rows.Close()

	var members []*models.Member
	for rows.Next() {
		var member models.Member
		err := rows.Scan(&member.Id, &member.Name)
		if err != nil {
			return nil, fmt.Errorf("failed to scan member in project %v: %w", projectId, err)
		}
		members = append(members, &member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate members in project %v: %w", projectId, err)
	}
	return members, nil
}

func GetMemberByName(projectId string, name string) (*models.Member, error) {
	row := db.QueryRow(`SELECT id, name FROM members WHERE project_id = $1 AND name = $2`, projectId, name)
	if err := row.Err(); err != nil {
		return nil, fmt.Errorf("failed to get member by name %v: %w", name, err)
	}
	var member models.Member
	err := row.Scan(&member.Id, &member.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to scan member by name %v: %w", name, err)
	}
	return &member, nil
}

func GetMemberById(projectId string, id int) (*models.Member, error) {
	row := db.QueryRow(`SELECT id, name FROM members WHERE project_id = $1 AND id = $2`, projectId, id)
	if err := row.Err(); err != nil {
		return nil, fmt.Errorf("failed to get member by id %v: %w", id, err)
	}
	var member models.Member
	err := row.Scan(&member.Id, &member.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to scan member by id %v: %w", id, err)
	}
	return &member, nil
}
