package database

import (
	"database/sql"
	"fmt"

	"github.com/thalkz/trikount/models"
)

func SavePushSubscription(projectId string, memberId int, endpoint, p256dh, auth string) error {
	_, err := db.Exec(`
		INSERT INTO push_subscriptions (project_id, member_id, endpoint, p256dh, auth)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT(project_id, endpoint) DO UPDATE SET
			member_id = excluded.member_id,
			p256dh = excluded.p256dh,
			auth = excluded.auth`,
		projectId, memberId, endpoint, p256dh, auth,
	)
	if err != nil {
		return fmt.Errorf("failed to save push subscription: %w", err)
	}
	return nil
}

func DeletePushSubscription(projectId string, endpoint string) error {
	_, err := db.Exec(`DELETE FROM push_subscriptions WHERE project_id = $1 AND endpoint = $2`, projectId, endpoint)
	if err != nil {
		return fmt.Errorf("failed to delete push subscription: %w", err)
	}
	return nil
}

func DeletePushSubscriptionByEndpoint(endpoint string) error {
	_, err := db.Exec(`DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
	if err != nil {
		return fmt.Errorf("failed to delete push subscription by endpoint: %w", err)
	}
	return nil
}

func HasPushSubscription(projectId string, endpoint string) (bool, error) {
	var id int
	err := db.QueryRow(`SELECT id FROM push_subscriptions WHERE project_id = $1 AND endpoint = $2`, projectId, endpoint).Scan(&id)
	if err == sql.ErrNoRows {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("failed to check push subscription: %w", err)
	}
	return true, nil
}

func GetPushSubscriptions(projectId string) ([]*models.PushSubscription, error) {
	rows, err := db.Query(`
		SELECT id, project_id, member_id, endpoint, p256dh, auth
		FROM push_subscriptions
		WHERE project_id = $1`,
		projectId,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query push subscriptions: %w", err)
	}
	defer rows.Close()

	subs := make([]*models.PushSubscription, 0)
	for rows.Next() {
		var sub models.PushSubscription
		if err := rows.Scan(&sub.Id, &sub.ProjectId, &sub.MemberId, &sub.Endpoint, &sub.P256dh, &sub.Auth); err != nil {
			return nil, fmt.Errorf("failed to scan push subscription: %w", err)
		}
		subs = append(subs, &sub)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate push subscriptions: %w", err)
	}
	return subs, nil
}

func GetConfig(key string) (string, error) {
	var value string
	err := db.QueryRow(`SELECT value FROM app_config WHERE key = $1`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	} else if err != nil {
		return "", fmt.Errorf("failed to read config %q: %w", key, err)
	}
	return value, nil
}

func SetConfig(key, value string) error {
	_, err := db.Exec(`
		INSERT INTO app_config (key, value) VALUES ($1, $2)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	if err != nil {
		return fmt.Errorf("failed to save config %q: %w", key, err)
	}
	return nil
}
