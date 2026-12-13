package page

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/error_helper"
	"github.com/thalkz/trikount/models"
)

func EditExpense() gin.HandlerFunc {
	return func(c *gin.Context) {
		expenseIdStr := c.Param("expenseId")
		projectId := c.Param("projectId")

		expenseId, err := strconv.Atoi(expenseIdStr)
		if err != nil {
			error_helper.HTML(http.StatusBadRequest, err, c)
			return
		}

		members, err := database.GetMembers(projectId)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}

		renderEditExpensePage(c, projectId, expenseId, members)
	}
}

func EditExpensePost() gin.HandlerFunc {
	return func(c *gin.Context) {
		expenseIdStr := c.Param("expenseId")
		projectId := c.Param("projectId")

		expenseId, err := strconv.Atoi(expenseIdStr)
		if err != nil {
			error_helper.HTML(http.StatusBadRequest, err, c)
			return
		}

		members, err := database.GetMembers(projectId)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}

		title := strings.TrimSpace(c.PostForm("name"))
		if title == "" {
			error_helper.HTML(http.StatusBadRequest, fmt.Errorf("expense title cannot be empty"), c)
			return
		}

		handleEditExpense(c, projectId, members, expenseId, title)
	}
}

func handleEditExpense(c *gin.Context, projectId string, members []*models.Member, expenseId int, title string) {
	amountStr := c.PostForm("amount")
	paidByStr := c.PostForm("paid_by")
	isTransfer := c.PostForm("is_transfer") == "on" || c.PostForm("isTransfer") == "on"
	dateStr := c.PostForm("date")

	amount, err := strconv.ParseFloat(amountStr, 64)
	if err != nil || amount <= 0 {
		error_helper.HTML(http.StatusBadRequest, fmt.Errorf("invalid expense amount"), c)
		return
	}

	paidBy, err := strconv.Atoi(paidByStr)
	if err != nil {
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	}

	isPaidByMember := false
	for _, member := range members {
		if member.Id == paidBy {
			isPaidByMember = true
			break
		}
	}
	if !isPaidByMember {
		error_helper.HTML(http.StatusBadRequest, fmt.Errorf("paid_by is not a member of the project"), c)
		return
	}

	var spendBy []int
	for _, member := range members {
		if c.PostForm(fmt.Sprintf("%v", member.Id)) == "on" {
			spendBy = append(spendBy, member.Id)
		}
	}
	if len(spendBy) == 0 {
		error_helper.HTML(http.StatusBadRequest, fmt.Errorf("cannot save an expense without participants"), c)
		return
	}

	createdAt, err := time.Parse(time.DateOnly, dateStr)
	if err != nil {
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	}

	err = database.EditExpense(projectId, expenseId, title, amount, paidBy, spendBy, isTransfer, createdAt)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s/expenses/%v", projectId, expenseId))
}

func renderEditExpensePage(c *gin.Context, projectId string, expenseId int, members []*models.Member) {
	type page struct {
		ProjectId   string
		ProjectName string
		ActiveTab   string
		IsEdit      bool
		Members     []*models.Member
		Expense     *models.Expense
	}

	project, err := database.GetProject(projectId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	expense, err := database.GetExpense(projectId, expenseId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	// Order members so that the paidBy member is first in the slice
	for i, member := range members {
		if member.Id == expense.PaidBy.Id {
			tmp := members[0]
			members[0] = members[i]
			members[i] = tmp
		}
	}

	c.HTML(http.StatusOK, "edit_expense.html", page{
		ProjectId:   projectId,
		ProjectName: project.Name,
		ActiveTab:   "expenses",
		IsEdit:      true,
		Expense:     expense,
		Members:     members,
	})
}
