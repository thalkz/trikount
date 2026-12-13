package cookies

import (
	"fmt"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"
)

func toCookieKey(projectId string) string {
	return fmt.Sprintf("%v_user_id", projectId)
}

func SetUserId(c *gin.Context, projectId string, userIdStr string) {
	userId, err := strconv.Atoi(userIdStr)
	if err != nil {
		log.Printf("ERROR: failed to parse userId to integer %v\n", userIdStr)
		return
	}

	cookieExpireSeconds := 60 * 60 * 24 * 365 // 1 Year
	key := toCookieKey(projectId)
	value := fmt.Sprintf("%v", userId)
	c.SetCookie(key, value, cookieExpireSeconds, "/", "", false, true)
}

func UnsetUserId(c *gin.Context, projectId string) {
	key := toCookieKey(projectId)
	c.SetCookie(key, "", 0, "/", "", false, true)
}

func GetUserId(c *gin.Context, projectId string) (int, error) {
	userIdStr, exists := c.GetQuery("user_id")
	if exists && userIdStr == "" {
		return -1, fmt.Errorf("user_id is being unset")
	} else if exists {
		userId, err := strconv.Atoi(userIdStr)
		if err != nil {
			return -1, fmt.Errorf("failed to parse user_id %v: %w", userIdStr, err)
		}
		return userId, nil
	}

	key := toCookieKey(projectId)
	cookieUserIdStr, err := c.Cookie(key)
	if err != nil {
		return -1, fmt.Errorf("failed to get userId from key=%v: %w", key, err)
	}

	userId, err := strconv.Atoi(cookieUserIdStr)
	if err != nil {
		return -1, fmt.Errorf("failed to parse userId %v: %w", cookieUserIdStr, err)
	}

	return userId, nil
}
