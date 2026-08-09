package main

import (
    "context"
    "log"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"
    "seend-server/config"
    "seend-server/database"
    "seend-server/handlers"
    "seend-server/middleware"
    "github.com/gin-gonic/gin"
)

var startTime = time.Now()

func main() {
    cfg := config.Load()
    db, err := database.Init(cfg.DatabaseURL)
    if err != nil {
        log.Fatal("Error DB:", err)
    }
    defer db.Close()

    hub := handlers.NewHub(db)
    go hub.Run()

    authH := handlers.NewAuthHandler(db, cfg)
    userH := handlers.NewUserHandler(db)
    chatH := handlers.NewChatHandler(db)

    gin.SetMode(gin.ReleaseMode)
    r := gin.New()
    r.Use(gin.Logger())
    r.Use(gin.Recovery())
    r.Use(timeoutMiddleware(30 * time.Second))

    // Público
    r.POST("/api/auth/register", authH.Register)
    r.POST("/api/auth/login", authH.Login)
    r.GET("/api/auth/check-username/:username", authH.CheckUsername)

    // Protegido
    api := r.Group("/api")
    api.Use(middleware.Auth(cfg.JWTSecret))
    {
        api.GET("/ws", hub.HandleWS)
        api.GET("/users", userH.GetUsers)
        api.GET("/users/:user_id", userH.GetProfile)
        api.GET("/chats", chatH.GetChats)
        api.POST("/chats/user/:user_id", chatH.CreateChat)
    }

    // Health check con métricas
    r.GET("/api/health", func(c *gin.Context) {
        var users, chats, pending int
        db.QueryRow("SELECT COUNT(*) FROM users").Scan(&users)
        db.QueryRow("SELECT COUNT(*) FROM chats").Scan(&chats)
        db.QueryRow("SELECT COUNT(*) FROM pending_messages").Scan(&pending)

        c.JSON(http.StatusOK, gin.H{
            "status":  "ok",
            "version": "1.0.0",
            "uptime":  time.Since(startTime).String(),
            "stats": gin.H{
                "users":            users,
                "chats":            chats,
                "pending_messages": pending,
            },
        })
    })

    // Graceful shutdown
    srv := &http.Server{Addr: ":" + cfg.Port, Handler: r}
    go func() {
        log.Printf("Seend server en puerto %s", cfg.Port)
        if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatal(err)
        }
    }()

    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
    log.Println("Cerrando servidor...")
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    srv.Shutdown(ctx)
}

func timeoutMiddleware(d time.Duration) gin.HandlerFunc {
    return func(c *gin.Context) {
        ctx, cancel := context.WithTimeout(c.Request.Context(), d)
        defer cancel()
        c.Request = c.Request.WithContext(ctx)
        c.Next()
    }
}
