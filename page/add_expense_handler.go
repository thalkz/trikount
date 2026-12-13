package page

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/cookies"
	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/error_helper"
	"github.com/thalkz/trikount/models"
	"github.com/thalkz/trikount/push"
)

func AddExpense() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")

		members, err := database.GetMembers(projectId)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}

		title := c.Query("name")
		isTransfer := c.Query("is_transfer") == "on"

		var spentBy []int
		for _, member := range members {
			if c.Query(fmt.Sprintf("%v", member.Id)) == "on" {
				spentBy = append(spentBy, member.Id)
			}
		}

		renderAddExpensePage(c, projectId, title, members, spentBy, isTransfer)
	}
}

func AddExpensePost() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")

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

		isTransfer := c.PostForm("is_transfer") == "on"

		var spentBy []int
		for _, member := range members {
			if c.PostForm(fmt.Sprintf("%v", member.Id)) == "on" {
				spentBy = append(spentBy, member.Id)
			}
		}
		if len(spentBy) == 0 {
			error_helper.HTML(http.StatusBadRequest, fmt.Errorf("cannot add an expense without participants"), c)
			return
		}

		handleAddExpense(c, projectId, title, members, spentBy, isTransfer)
	}
}

func handleAddExpense(c *gin.Context, projectId string, title string, members []*models.Member, spentBy []int, isTransfer bool) {
	amountStr := c.PostForm("amount")
	amount, err := strconv.ParseFloat(amountStr, 64)
	if err != nil {
		err = fmt.Errorf("failed to parse amount: %w", err)
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	} else if amount <= 0 {
		err = fmt.Errorf("cannot add an expense with amount <= 0")
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	}

	paidByStr := c.PostForm("paid_by")
	paidBy, err := strconv.Atoi(paidByStr)
	if err != nil {
		err = fmt.Errorf("failed to parse paid_by: %w", err)
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	}
	isPaidByMember := false
	paidByName := ""
	for _, member := range members {
		if member.Id == paidBy {
			isPaidByMember = true
			paidByName = member.Name
			break
		}
	}
	if !isPaidByMember {
		err = fmt.Errorf("paid_by is not a member of the project")
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	}

	dateStr := c.PostForm("date")
	createdAt, err := time.Parse(time.DateOnly, dateStr)
	if err != nil {
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	}

	err = database.AddExpense(projectId, title, amount, paidBy, spentBy, isTransfer, createdAt)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	if project, err := database.GetProject(projectId); err == nil {
		userId, _ := cookies.GetUserId(c, projectId)
		push.NotifyNewExpense(projectId, project.Name, title, amount, paidByName, isTransfer, userId)
	}

	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s/expenses", projectId))
}

func renderAddExpensePage(c *gin.Context, projectId string, title string, members []*models.Member, spentBy []int, isTransfer bool) {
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

	amountStr := c.Query("amount")
	amount, _ := strconv.ParseFloat(amountStr, 64)

	paidByStr := c.Query("paid_by")
	paidById, _ := strconv.Atoi(paidByStr)
	userId, _ := cookies.GetUserId(c, projectId)

	paidByMember := &models.Member{}
	if paidById > 0 {
		var err error
		paidByMember, err = database.GetMemberById(projectId, paidById)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}
	} else if userId != -1 {
		var err error
		paidByMember, err = database.GetMemberById(projectId, userId)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}
	}

	var spendByMembers []*models.Member
	if len(spentBy) == 0 {
		spendByMembers = members
	} else {
		for _, member := range members {
			for _, id := range spentBy {
				if id == member.Id {
					spendByMembers = append(spendByMembers, member)
					break
				}
			}
		}
	}

	c.HTML(http.StatusOK, "edit_expense.html", page{
		ProjectId:   projectId,
		ProjectName: project.Name,
		ActiveTab:   "add",
		IsEdit:      false,
		Members:     members,
		Expense: &models.Expense{
			Title:      title,
			Amount:     amount,
			PaidBy:     *paidByMember,
			SpentBy:    spendByMembers,
			IsTransfer: isTransfer,
		},
	})
}
