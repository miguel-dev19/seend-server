package handlers

import (
    "database/sql"
    "log"
    "net/http"
    "seend-server/models"
    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
)

type ChatHandler struct{ db *sql.DB }

func NewChatHandler(db *sql.DB) *ChatHandler { return &ChatHandler{db: db} }

func (h *ChatHandler) GetChats(c *gin.Context) {
    userID := c.GetString("user_id")
    rows, err := h.db.Query(`
        SELECT 
            c.id,
            CASE WHEN c.user1_id=$1 THEN u2.username ELSE u1.username END,
            CASE WHEN c.user1_id=$1 THEN u2.profile_pic ELSE u1.profile_pic END,
            CASE WHEN c.user1_id=$1 THEN u2.id ELSE u1.id END,
            CASE WHEN c.user1_id=$1 THEN u2.info ELSE u1.info END,
            CASE WHEN c.user1_id=$1 THEN u2.is_online ELSE u1.is_online END,
            CASE WHEN c.user1_id=$1 THEN u2.last_seen ELSE u1.last_seen END,
            COALESCE((SELECT content FROM pending_messages WHERE chat_id=c.id ORDER BY created_at DESC LIMIT 1), '') as last_msg,
            COALESCE((SELECT created_at FROM pending_messages WHERE chat_id=c.id ORDER BY created_at DESC LIMIT 1)::text, '') as last_time,
            COALESCE((SELECT status FROM pending_messages WHERE chat_id=c.id AND receiver_id=$1 ORDER BY created_at DESC LIMIT 1), '') as last_status,
            (SELECT COUNT(*) FROM pending_messages WHERE chat_id=c.id AND receiver_id=$1 AND status='pending') as unread
        FROM chats c
        JOIN users u1 ON c.user1_id=u1.id 
        JOIN users u2 ON c.user2_id=u2.id
        WHERE c.user1_id=$1 OR c.user2_id=$1 
        ORDER BY last_time DESC NULLS LAST
    `, userID)
    if err != nil {
        log.Printf("Error GetChats: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
        return
    }
    defer rows.Close()

    chats := []models.ChatResponse{}
    for rows.Next() {
        var ch models.ChatResponse
        var lastTime sql.NullString
        if err := rows.Scan(&ch.ID, &ch.OtherUser.Username, &ch.OtherUser.ProfilePic,
            &ch.OtherUser.ID, &ch.OtherUser.Info, &ch.OtherUser.IsOnline,
            &ch.OtherUser.LastSeen, &ch.LastMessage, &lastTime, &ch.LastMsgStatus, &ch.UnreadCount); err != nil {
            log.Printf("Error scan chat: %v", err)
            continue
        }
        if lastTime.Valid {
            ch.LastTime = lastTime.String
        }
        chats = append(chats, ch)
    }
    c.JSON(http.StatusOK, chats)
}

func (h *ChatHandler) CreateChat(c *gin.Context) {
    userID := c.GetString("user_id")
    otherID := c.Param("user_id")
    if userID == otherID {
        c.JSON(http.StatusBadRequest, gin.H{"error": "No puedes chatear contigo mismo"})
        return
    }
    var chatID string
    err := h.db.QueryRow("SELECT id FROM chats WHERE (user1_id=$1 AND user2_id=$2) OR (user1_id=$2 AND user2_id=$1)",
        userID, otherID).Scan(&chatID)
    if err == sql.ErrNoRows {
        chatID = uuid.New().String()
        if _, err := h.db.Exec("INSERT INTO chats (id, user1_id, user2_id) VALUES ($1,$2,$3)",
            chatID, userID, otherID); err != nil {
            log.Printf("Error CreateChat: %v", err)
            c.JSON(http.StatusInternalServerError, gin.H{"error": "Error creando chat"})
            return
        }
    } else if err != nil {
        log.Printf("Error query chat: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
        return
    }
    c.JSON(http.StatusOK, gin.H{"chat_id": chatID})
}
