package page

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/cookies"
	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/error_helper"
	"github.com/thalkz/trikount/models"
)

func Expense() gin.HandlerFunc {
	return func(c *gin.Context) {
		expenseIdStr := c.Param("expenseId")
		projectId := c.Param("projectId")

		expenseId, err := strconv.Atoi(expenseIdStr)
		if err != nil {
			error_helper.HTML(http.StatusBadRequest, err, c)
			return
		}

		renderExpensePage(c, projectId, expenseId)
	}
}

func ExpensePost() gin.HandlerFunc {
	return func(c *gin.Context) {
		expenseIdStr := c.Param("expenseId")
		projectId := c.Param("projectId")

		expenseId, err := strconv.Atoi(expenseIdStr)
		if err != nil {
			error_helper.HTML(http.StatusBadRequest, err, c)
			return
		}

		if c.PostForm("delete") == "on" {
			handleDeleteExpense(c, projectId, expenseId)
			return
		}

		c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s/expenses/%v", projectId, expenseId))
	}
}

func handleDeleteExpense(c *gin.Context, projectId string, expenseId int) {
	err := database.DeleteExpense(projectId, expenseId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s/expenses", projectId))
}

func renderExpensePage(c *gin.Context, projectId string, expenseId int) {
	type page struct {
		ProjectId   string
		ProjectName string
		ActiveTab   string
		Expense     *models.Expense
		UserId      int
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

	userId, _ := cookies.GetUserId(c, projectId)

	c.HTML(http.StatusOK, "expense.html", page{
		Expense:     expense,
		ProjectId:   projectId,
		ProjectName: project.Name,
		ActiveTab:   "expenses",
		UserId:      userId,
	})
}
