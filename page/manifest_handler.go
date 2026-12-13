package page

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/database"
)

type webManifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

type webManifest struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	ShortName       string            `json:"short_name"`
	Description     string            `json:"description"`
	StartURL        string            `json:"start_url"`
	Scope           string            `json:"scope"`
	Display         string            `json:"display"`
	BackgroundColor string            `json:"background_color"`
	ThemeColor      string            `json:"theme_color"`
	Icons           []webManifestIcon `json:"icons"`
}

func ProjectManifest() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")
		project, err := database.GetProject(projectId)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.Status(http.StatusNotFound)
				return
			}
			c.Status(http.StatusInternalServerError)
			return
		}

		projectName := strings.TrimSpace(project.Name)
		fullName := "Trikount"
		shortName := "Trikount"
		if projectName != "" {
			fullName = fmt.Sprintf("%s — Trikount", projectName)
			shortName = projectName
		}

		projectURL := fmt.Sprintf("/t/%s/", project.Id)
		manifest := webManifest{
			ID:              projectURL,
			Name:            fullName,
			ShortName:       shortName,
			Description:     "Partage de dépenses entre amis, sans compte ni publicité.",
			StartURL:        projectURL,
			Scope:           "/",
			Display:         "standalone",
			BackgroundColor: "#f6f7f9",
			ThemeColor:      "#0f9d6e",
			Icons: []webManifestIcon{
				{
					Src:     "/assets/icons/icon-192.png",
					Sizes:   "192x192",
					Type:    "image/png",
					Purpose: "any maskable",
				},
				{
					Src:     "/assets/icons/icon-512.png",
					Sizes:   "512x512",
					Type:    "image/png",
					Purpose: "any maskable",
				},
			},
		}

		payload, err := json.Marshal(manifest)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}

		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "application/manifest+json; charset=utf-8", payload)
	}
}
