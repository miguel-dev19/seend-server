package handlers

import (
    "database/sql"
    "net/http"
    "time"
    "seend-server/config"
    "seend-server/models"
    "seend-server/utils"
    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
    db  *sql.DB
    cfg *config.Config
}

func NewAuthHandler(db *sql.DB, cfg *config.Config) *AuthHandler {
    return &AuthHandler{db: db, cfg: cfg}
}

func (h *AuthHandler) Register(c *gin.Context) {
    var req models.RegisterRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "Datos invalidos"})
        return
    }
    var exists bool
    h.db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE username=$1)", req.Username).Scan(&exists)
    if exists {
        c.JSON(http.StatusConflict, gin.H{"error": "Usuario ya existe"})
        return
    }
    hash, _ := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
    userID := uuid.New().String()
    now := time.Now().UTC()
    h.db.Exec(`INSERT INTO users (id, username, password_hash, profile_pic, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6)`,
        userID, req.Username, string(hash), req.Photo, now, now)
    token, _ := utils.GenerateToken(userID, req.Username, h.cfg.JWTSecret)
    c.JSON(http.StatusCreated, models.TokenResponse{
        Token: token,
        User: models.User{ID: userID, Username: req.Username, ProfilePic: req.Photo, Info: "Hola! Estoy usando Seend.", LastSeen: now, IsOnline: true},
    })
}

func (h *AuthHandler) Login(c *gin.Context) {
    var req models.LoginRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "Datos invalidos"})
        return
    }
    var user models.User
    err := h.db.QueryRow("SELECT id, username, password_hash, profile_pic, info FROM users WHERE username=$1", req.Username).
        Scan(&user.ID, &user.Username, &user.PasswordHash, &user.ProfilePic, &user.Info)
    if err != nil || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
        c.JSON(http.StatusUnauthorized, gin.H{"error": "Credenciales invalidas"})
        return
    }
    now := time.Now().UTC()
    h.db.Exec("UPDATE users SET is_online=true, last_seen=$1, updated_at=$1 WHERE id=$2", now, user.ID)
    token, _ := utils.GenerateToken(user.ID, user.Username, h.cfg.JWTSecret)
    c.JSON(http.StatusOK, models.TokenResponse{
        Token: token,
        User: models.User{ID: user.ID, Username: user.Username, ProfilePic: user.ProfilePic, Info: user.Info, LastSeen: now, IsOnline: true},
    })
}

func (h *AuthHandler) CheckUsername(c *gin.Context) {
    username := c.Param("username")
    var exists bool
    h.db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE username=$1)", username).Scan(&exists)
    if exists {
        c.JSON(http.StatusOK, gin.H{"username": username, "available": false, "message": "No disponible"})
        return
    }
    c.JSON(http.StatusOK, gin.H{"username": username, "available": true, "message": "Disponible"})
}
