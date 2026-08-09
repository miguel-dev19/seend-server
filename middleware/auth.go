package middleware

import (
    "net/http"
    "strings"
    "seend-server/utils"
    "github.com/gin-gonic/gin"
)

func Auth(secret string) gin.HandlerFunc {
    return func(c *gin.Context) {
        header := c.GetHeader("Authorization")
        if header == "" {
            c.JSON(http.StatusUnauthorized, gin.H{"error": "Token requerido"})
            c.Abort()
            return
        }
        claims, err := utils.ValidateToken(strings.Replace(header, "Bearer ", "", 1), secret)
        if err != nil {
            c.JSON(http.StatusUnauthorized, gin.H{"error": "Token invalido"})
            c.Abort()
            return
        }
        c.Set("user_id", claims.UserID)
        c.Set("username", claims.Username)
        c.Next()
    }
}
