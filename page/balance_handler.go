package page

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/cookies"
	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/error_helper"
	"github.com/thalkz/trikount/format"
	"github.com/thalkz/trikount/models"
)

func Balance() gin.HandlerFunc {
	type page struct {
		ProjectId      string
		ProjectName    string
		ActiveTab      string
		Project        *models.Project
		Balance        []*models.MemberBalance
		MaxAbsBalance  float64
		TotalSpent     string
		HasExpenses    bool
		Transfers      []*models.Transfer
		ShowTutorial   bool
		ChooseUsername bool
		UserId         int
		CurrentMember  *models.MemberBalance
	}

	return func(c *gin.Context) {
		projectId := c.Param("projectId")
		hideTutorial := c.Query("show_tutorial") == "false"

		if hideTutorial {
			cookies.UnsetShowTutorial(c)
		}

		shouldShowTutorial := !hideTutorial && cookies.ShouldShowTutorial(c)

		project, err := database.GetProject(projectId)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}

		balance, err := database.GetBalance(projectId)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}

		userId, err := cookies.GetUserId(c, projectId)
		chooseUsername := err != nil

		var currentMember *models.MemberBalance
		if !chooseUsername {
			for _, m := range balance.Members {
				if m.Id == userId {
					currentMember = m
					break
				}
			}
		}

		totalSpent, err := database.GetTotalSpent(projectId)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}

		c.HTML(http.StatusOK, "balance.html", page{
			ProjectId:      projectId,
			ProjectName:    project.Name,
			ActiveTab:      "balance",
			Project:        project,
			Transfers:      balance.GetTransfers(),
			TotalSpent:     format.ToEuro(totalSpent),
			HasExpenses:    totalSpent > 0.005,
			Balance:        balance.Members,
			MaxAbsBalance:  balance.MaxAbsBalance(),
			ShowTutorial:   shouldShowTutorial,
			ChooseUsername: chooseUsername,
			UserId:         userId,
			CurrentMember:  currentMember,
		})
	}
}
