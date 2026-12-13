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
		delete := c.Query("delete")

		expenseId, err := strconv.Atoi(expenseIdStr)
		if err != nil {
			error_helper.HTML(http.StatusBadRequest, err, c)
			return
		}

		if delete == "on" {
			handleDeleteExpense(c, projectId, expenseId)
		} else {
			renderExpensePage(c, projectId, expenseId)
		}
	}
}

func handleDeleteExpense(c *gin.Context, projectId string, expenseId int) {
	err := database.DeleteExpense(projectId, expenseId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	c.Redirect(http.StatusFound, fmt.Sprintf("/t/%s/expenses", projectId))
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
