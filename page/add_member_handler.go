package page

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/error_helper"
)

func AddMembers() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")
		renderAddMembersPage(c, projectId)
	}
}

func AddMembersPost() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")
		rawNames := c.PostFormArray("name")

		memberNames := make([]string, 0, len(rawNames))
		for _, name := range rawNames {
			trimmed := strings.TrimSpace(name)
			if trimmed != "" {
				memberNames = append(memberNames, trimmed)
			}
		}

		if len(memberNames) == 0 {
			error_helper.HTML(http.StatusBadRequest, fmt.Errorf("at least one participant name is required"), c)
			return
		}

		handleAddMembers(c, projectId, memberNames)
	}
}

func handleAddMembers(c *gin.Context, projectId string, memberNames []string) {
	for _, name := range memberNames {
		err := database.AddMember(projectId, name)
		if err != nil {
			error_helper.HTML(http.StatusInternalServerError, err, c)
			return
		}
	}

	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/t/%s", projectId))
}

func renderAddMembersPage(c *gin.Context, projectId string) {
	type page struct {
		ProjectId   string
		ProjectName string
		ActiveTab   string
		HasMembers  bool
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

	c.HTML(http.StatusOK, "add_members.html", page{
		ProjectId:   projectId,
		ProjectName: project.Name,
		ActiveTab:   "settings",
		HasMembers:  len(members) > 0,
	})
}
