package models

import "time"

type User struct {
    ID           string    `json:"id"`
    Username     string    `json:"username"`
    PasswordHash string    `json:"-"`
    ProfilePic   string    `json:"profile_pic"`
    Info         string    `json:"info"`
    LastSeen     time.Time `json:"last_seen"`
    IsOnline     bool      `json:"is_online"`
    IsTyping     bool      `json:"is_typing"`
}

type RegisterRequest struct {
    Username string `json:"username" binding:"required,min=3,max=30"`
    Password string `json:"password" binding:"required,min=6"`
    Photo    string `json:"photo"`
}

type LoginRequest struct {
    Username string `json:"username" binding:"required"`
    Password string `json:"password" binding:"required"`
}

type TokenResponse struct {
    Token string `json:"token"`
    User  User   `json:"user"`
}
