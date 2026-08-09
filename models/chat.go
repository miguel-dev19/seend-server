package models

import "time"

type ChatResponse struct {
    ID            string `json:"id"`
    OtherUser     User   `json:"other_user"`
    LastMessage   string `json:"last_message"`
    LastTime      string `json:"last_time"`
    UnreadCount   int    `json:"unread_count"`
    LastMsgStatus string `json:"last_msg_status"`
}

type User struct {
    ID         string    `json:"id"`
    Username   string    `json:"username"`
    ProfilePic string    `json:"profile_pic"`
    Info       string    `json:"info"`
    LastSeen   time.Time `json:"last_seen"`
    IsOnline   bool      `json:"is_online"`
    IsTyping   bool      `json:"is_typing"`
}
