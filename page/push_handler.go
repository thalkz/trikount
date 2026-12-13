package page

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/cookies"
	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/models"
	"github.com/thalkz/trikount/push"
)

type pushSubscribeRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

type pushEndpointRequest struct {
	Endpoint string `json:"endpoint"`
}

func PushSubscribe() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")

		exists, err := database.CheckExists(projectId)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erreur serveur"})
			return
		}
		if !exists {
			c.JSON(http.StatusNotFound, gin.H{"error": "projet introuvable"})
			return
		}

		var req pushSubscribeRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "requête invalide"})
			return
		}

		if err := push.ValidateSubscription(req.Endpoint, req.Keys.P256dh, req.Keys.Auth); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		userId, _ := cookies.GetUserId(c, projectId)
		if err := database.SavePushSubscription(projectId, userId, req.Endpoint, req.Keys.P256dh, req.Keys.Auth); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "impossible d'enregistrer l'abonnement"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func PushUnsubscribe() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")

		var req pushEndpointRequest
		if err := c.ShouldBindJSON(&req); err != nil || req.Endpoint == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "endpoint requis"})
			return
		}

		if err := database.DeletePushSubscription(projectId, req.Endpoint); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "impossible de supprimer l'abonnement"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func PushStatus() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")

		var req pushEndpointRequest
		if err := c.ShouldBindJSON(&req); err != nil || req.Endpoint == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "endpoint requis"})
			return
		}

		subscribed, err := database.HasPushSubscription(projectId, req.Endpoint)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erreur serveur"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"subscribed": subscribed})
	}
}

func PushTest() gin.HandlerFunc {
	return func(c *gin.Context) {
		projectId := c.Param("projectId")

		var req pushEndpointRequest
		if err := c.ShouldBindJSON(&req); err != nil || req.Endpoint == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "endpoint requis"})
			return
		}

		project, err := database.GetProject(projectId)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "projet introuvable"})
			return
		}

		subs, err := database.GetPushSubscriptions(projectId)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erreur serveur"})
			return
		}

		var target *models.PushSubscription
		for _, s := range subs {
			if s.Endpoint == req.Endpoint {
				target = s
				break
			}
		}
		if target == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "abonnement introuvable"})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()

		status, err := push.Send(ctx, target, push.Payload{
			Title: project.Name,
			Body:  "Les notifications sont bien activées pour ce Trikount !",
			URL:   fmt.Sprintf("/t/%s/expenses", projectId),
		})
		if err != nil {
			if status == http.StatusNotFound || status == http.StatusGone {
				_ = database.DeletePushSubscriptionByEndpoint(target.Endpoint)
				c.JSON(http.StatusGone, gin.H{"error": "abonnement expiré, réactive les notifications"})
				return
			}
			c.JSON(http.StatusBadGateway, gin.H{"error": "échec de l'envoi de la notification"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
