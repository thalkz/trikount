package page

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/cookies"
	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/error_helper"
	"github.com/thalkz/trikount/models"
	"github.com/thalkz/trikount/push"
)

func Settings() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")
		renderSettingsPage(c, projectId)
	}
}

func SettingsPost() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")
		deleteProject := c.PostForm("delete") == "on"
		removeMemberId := c.PostForm("remove_member")
		projectName := strings.TrimSpace(c.PostForm("name"))

		if deleteProject {
			handleDeleteProject(c, projectId)
		} else if removeMemberId != "" {
			handleRemoveMember(c, projectId, removeMemberId)
		} else if projectName != "" {
			handleRenameProject(c, projectId, projectName)
		} else {
			c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s/settings", projectId))
		}
	}
}

func handleDeleteProject(c *gin.Context, projectId string) {
	err := database.DeleteProject(projectId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}
	c.Redirect(http.StatusSeeOther, "/")
}

func handleRemoveMember(c *gin.Context, projectId string, removeMemberId string) {
	memberId, err := strconv.Atoi(removeMemberId)
	if err != nil {
		error_helper.HTML(http.StatusBadRequest, fmt.Errorf("failed to parse member_id to remove: %w", err), c)
		return
	}

	err = database.RemoveMember(projectId, memberId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}
	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s/settings", projectId))
}

func handleRenameProject(c *gin.Context, projectId string, projectName string) {
	err := database.RenameProject(projectId, projectName)
	if err != nil {
		error_helper.HTML(http.StatusBadRequest, err, c)
		return
	}
	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s", projectId))
}

func renderSettingsPage(c *gin.Context, projectId string) {
	type page struct {
		ProjectId      string
		ProjectName    string
		ActiveTab      string
		Project        *models.Project
		Members        []*models.Member
		UserId         int
		VapidPublicKey string
	}

	project, err := database.GetProject(projectId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	members, err := database.GetMembers(projectId)
	if err != nil {
		error_helper.HTML(http.StatusInternalServerError, err, c)
		return
	}

	userId, _ := cookies.GetUserId(c, projectId)

	c.HTML(http.StatusOK, "settings.html", page{
		ProjectId:      project.Id,
		ProjectName:    project.Name,
		ActiveTab:      "settings",
		Project:        project,
		Members:        members,
		UserId:         userId,
		VapidPublicKey: push.PublicKey(),
	})
}
