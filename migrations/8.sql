PRAGMA user_version = 9;

ALTER TABLE expenses
    ADD COLUMN split_type text NOT NULL DEFAULT 'equal';

ALTER TABLE spent_by
    ADD COLUMN weight real NOT NULL DEFAULT 1.0;

DROP VIEW IF EXISTS v_parts;

CREATE VIEW v_parts AS
    SELECT
        spent_by.expense_id,
        expenses.project_id,
        expenses.title,
        expenses.amount / SUM(spent_by.weight) AS amount,
        expenses.is_transfer
    FROM expenses
    JOIN spent_by ON expenses.id = spent_by.expense_id
    GROUP BY expenses.id;

DROP VIEW IF EXISTS v_spent_balance;

CREATE VIEW v_spent_balance AS
    SELECT
        spent_by.member_id,
        SUM(v_parts.amount * spent_by.weight) AS amount,
        SUM(iif(NOT v_parts.is_transfer, v_parts.amount * spent_by.weight, 0)) AS no_transfer_amount
    FROM v_parts
    JOIN spent_by ON spent_by.expense_id = v_parts.expense_id
    GROUP BY spent_by.member_id;
