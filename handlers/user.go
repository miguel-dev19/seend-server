package handlers

import (
    "database/sql"
    "net/http"
    "seend-server/models"
    "github.com/gin-gonic/gin"
)

type UserHandler struct{ db *sql.DB }

func NewUserHandler(db *sql.DB) *UserHandler { return &UserHandler{db: db} }

func (h *UserHandler) GetUsers(c *gin.Context) {
    userID := c.GetString("user_id")
    rows, _ := h.db.Query("SELECT id, username, profile_pic, info, last_seen, is_online, is_typing FROM users WHERE id != $1 ORDER BY is_online DESC, last_seen DESC LIMIT 100", userID)
    defer rows.Close()
    users := []models.User{}
    for rows.Next() {
        var u models.User
        rows.Scan(&u.ID, &u.Username, &u.ProfilePic, &u.Info, &u.LastSeen, &u.IsOnline, &u.IsTyping)
        users = append(users, u)
    }
    c.JSON(http.StatusOK, users)
}

func (h *UserHandler) GetProfile(c *gin.Context) {
    var u models.User
    err := h.db.QueryRow("SELECT id, username, profile_pic, info, last_seen, is_online FROM users WHERE id=$1", c.Param("user_id")).
        Scan(&u.ID, &u.Username, &u.ProfilePic, &u.Info, &u.LastSeen, &u.IsOnline)
    if err != nil {
        c.JSON(http.StatusNotFound, gin.H{"error": "Usuario no encontrado"})
        return
    }
    c.JSON(http.StatusOK, u)
}
