package database

import (
	"fmt"
	"time"

	"github.com/thalkz/trikount/models"
)

func AddExpense(projectId string, title string, amount float64, paidBy int, splits []models.ExpenseSplit, splitType string, isTransfer bool, createdAt time.Time) error {
	if splitType == "" {
		splitType = models.SplitTypeEqual
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	row := tx.QueryRow(`INSERT INTO expenses (title, amount, project_id, paid_by, is_transfer, created_at, split_type)
		values($1, $2, $3, $4, $5, $6, $7) RETURNING id`, title, amount, projectId, paidBy, isTransfer, createdAt.Format(time.DateTime), splitType)
	var expenseId int
	err = row.Scan(&expenseId)
	if err != nil {
		return fmt.Errorf("failed to insert expense: %w", err)
	}

	for _, split := range splits {
		_, err = tx.Exec(`INSERT INTO spent_by (expense_id, member_id, weight) values($1, $2, $3)`, expenseId, split.Member.Id, split.Weight)
		if err != nil {
			return fmt.Errorf("failed to insert spender: %w", err)
		}
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit tx: %w", err)
	}

	return nil
}

func EditExpense(projectId string, expenseId int, title string, amount float64, paidBy int, splits []models.ExpenseSplit, splitType string, isTransfer bool, createdAt time.Time) error {
	if splitType == "" {
		splitType = models.SplitTypeEqual
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.Exec(`UPDATE expenses 
		SET title = ?, amount = ?, paid_by = ?, is_transfer = ?, created_at = ?, split_type = ?
		WHERE id = ? AND project_id = ?`,
		title, amount, paidBy, isTransfer, createdAt.Format(time.DateTime), splitType, expenseId, projectId)
	if err != nil {
		return fmt.Errorf("failed to update expense: %w", err)
	}

	_, err = tx.Exec(`DELETE FROM spent_by WHERE expense_id = $1`, expenseId)
	if err != nil {
		return fmt.Errorf("failed to delete old spent_by: %w", err)
	}

	for _, split := range splits {
		_, err = tx.Exec(`INSERT INTO spent_by (expense_id, member_id, weight) values($1, $2, $3)`, expenseId, split.Member.Id, split.Weight)
		if err != nil {
			return fmt.Errorf("failed to insert spender: %w", err)
		}
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit tx: %w", err)
	}

	return nil
}

func DeleteExpense(projectId string, expenseId int) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.Exec("DELETE FROM expenses WHERE id = ? AND project_id = ?", expenseId, projectId)
	if err != nil {
		return fmt.Errorf("failed to delete from expenses: %w", err)
	}

	_, err = tx.Exec("DELETE FROM spent_by WHERE expense_id = ?", expenseId)
	if err != nil {
		return fmt.Errorf("failed to delete from spent_by: %w", err)
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit tx: %w", err)
	}

	return nil
}

func GetExpenses(projectId string) ([]*models.Expense, error) {
	rows, err := db.Query(`SELECT expenses.id, expenses.title, expenses.amount, members.id, members.name, expenses.is_transfer, expenses.created_at
		FROM expenses 
		JOIN members ON expenses.paid_by = members.id
		WHERE expenses.project_id = $1
		ORDER BY expenses.created_at desc, expenses.id desc`, projectId)
	if err != nil {
		return nil, fmt.Errorf("failed to get expenses: %w", err)
	}
	defer rows.Close()

	var expenses []*models.Expense
	for rows.Next() {
		var expense models.Expense
		var createdAtStr string
		err := rows.Scan(&expense.Id, &expense.Title, &expense.Amount, &expense.PaidBy.Id, &expense.PaidBy.Name, &expense.IsTransfer, &createdAtStr)
		if err != nil {
			return nil, fmt.Errorf("failed to scan expense row: %w", err)
		}
		expense.CreatedAt, err = time.Parse(time.DateTime, createdAtStr)
		if err != nil {
			return nil, fmt.Errorf("failed to parse time: %w", err)
		}
		expenses = append(expenses, &expense)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("failed to scan expenses: %w", err)
	}

	return expenses, nil
}

func GetExpenseWithParts(projectId string, memberId int) ([]*models.ExpenseWithPart, error) {
	rows, err := db.Query(`SELECT expenses.id, expenses.title, expenses.amount, members.id, members.name, expenses.is_transfer, expenses.created_at, iif(user_spent.member_id = ? AND v_parts.is_transfer = False, v_parts.amount * user_spent.weight, 0) as part
			FROM expenses
			JOIN members ON expenses.paid_by = members.id
			JOIN v_parts ON v_parts.expense_id = expenses.id		
			LEFT JOIN (SELECT * FROM spent_by WHERE member_id = ?) as user_spent ON expenses.id = user_spent.expense_id
		WHERE expenses.project_id = ?
		ORDER BY expenses.created_at desc, expenses.id desc`, memberId, memberId, projectId)
	if err != nil {
		return nil, fmt.Errorf("failed to get expense with parts: %w", err)
	}
	defer rows.Close()

	var expenseWithParts []*models.ExpenseWithPart
	for rows.Next() {
		var expense models.ExpenseWithPart
		var createdAtStr string
		err := rows.Scan(&expense.Id, &expense.Title, &expense.Amount, &expense.PaidBy.Id, &expense.PaidBy.Name, &expense.IsTransfer, &createdAtStr, &expense.Part)
		if err != nil {
			return nil, fmt.Errorf("failed to scan expense row: %w", err)
		}
		expense.CreatedAt, err = time.Parse(time.DateTime, createdAtStr)
		if err != nil {
			return nil, fmt.Errorf("failed to parse time: %w", err)
		}
		expenseWithParts = append(expenseWithParts, &expense)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("failed to scan expense with parts: %w", err)
	}

	return expenseWithParts, nil
}

func GetTotalSpent(projectId string) (float64, error) {
	row := db.QueryRow(`SELECT COALESCE(SUM(amount), 0.0) AS total FROM expenses WHERE project_id = $1 AND is_transfer = FALSE`, projectId)
	var total float64
	err := row.Scan(&total)
	if err != nil {
		return 0.0, fmt.Errorf("failed to scan total expense: %w", err)
	}
	return total, nil
}

func GetExpense(projectId string, id int) (*models.Expense, error) {
	row := db.QueryRow(`SELECT expenses.id, expenses.title, expenses.amount, members.id, members.name, expenses.is_transfer, expenses.created_at, expenses.split_type
		FROM expenses 
		JOIN members ON expenses.paid_by = members.id
		WHERE expenses.id = $1 AND expenses.project_id = $2`, id, projectId)

	var expense models.Expense
	var createdAtStr string
	err := row.Scan(&expense.Id, &expense.Title, &expense.Amount, &expense.PaidBy.Id, &expense.PaidBy.Name, &expense.IsTransfer, &createdAtStr, &expense.SplitType)
	if err != nil {
		return nil, fmt.Errorf("failed to scan expense: %w", err)
	}
	expense.CreatedAt, err = time.Parse(time.DateTime, createdAtStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse time: %w", err)
	}

	err = row.Err()
	if err != nil {
		return nil, fmt.Errorf("failed to get expense: %w", err)
	}

	rows, err := db.Query(`SELECT members.id, members.name, spent_by.weight
		FROM spent_by
		JOIN members ON spent_by.member_id = members.id
		WHERE spent_by.expense_id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get spent_by members: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var member models.Member
		var weight float64
		err = rows.Scan(&member.Id, &member.Name, &weight)
		if err != nil {
			return nil, fmt.Errorf("failed to scan spent_by member: %w", err)
		}
		expense.SpentBy = append(expense.SpentBy, &member)
		expense.Splits = append(expense.Splits, &models.ExpenseSplit{
			Member: member,
			Weight: weight,
		})
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("failed to get spent_by members: %w", err)
	}

	return &expense, nil
}

func GetBalance(projectId string) (*models.Balance, error) {
	rows, err := db.Query(`
	SELECT members.id, members.name, COALESCE(v_paid_balance.amount, 0) paid, COALESCE(v_spent_balance.amount, 0) spent, COALESCE(v_spent_balance.no_transfer_amount, 0) no_transfer_spent 
		FROM members
  			LEFT JOIN v_paid_balance ON members.id = v_paid_balance.member_id
  			LEFT JOIN v_spent_balance ON members.id = v_spent_balance.member_id
			WHERE members.project_id = $1;`, projectId)
	if err != nil {
		return nil, fmt.Errorf("failed to get spent balance: %w", err)
	}
	defer rows.Close()

	var balance []*models.MemberBalance
	for rows.Next() {
		var memberBalance models.MemberBalance
		err = rows.Scan(&memberBalance.Id, &memberBalance.Name, &memberBalance.Paid, &memberBalance.Spent, &memberBalance.NoTransferSpent)
		if err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}
		balance = append(balance, &memberBalance)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("failed to get spent balance: %w", err)
	}
	return &models.Balance{Members: balance}, nil
}
