PRAGMA user_version = 8;

CREATE TABLE IF NOT EXISTS push_subscriptions (
    id integer NOT NULL PRIMARY KEY AUTOINCREMENT,
    project_id text NOT NULL,
    member_id integer NOT NULL DEFAULT -1,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    created_at text NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(project_id, endpoint),
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_push_subscriptions_project_id
    ON push_subscriptions(project_id);

CREATE TABLE IF NOT EXISTS app_config (
    key text NOT NULL PRIMARY KEY,
    value text NOT NULL
);
