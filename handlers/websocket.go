package handlers

import (
    "database/sql"
    "encoding/json"
    "log"
    "net/http"
    "sync"
    "time"
    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "github.com/gorilla/websocket"
    "github.com/lib/pq"
)

var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

type Client struct {
    UserID string
    Conn   *websocket.Conn
    Send   chan []byte
}

type Hub struct {
    clients    map[string]*Client
    db         *sql.DB
    register   chan *Client
    unregister chan *Client
    mu         sync.RWMutex
}

func NewHub(db *sql.DB) *Hub {
    return &Hub{
        clients:    make(map[string]*Client),
        db:         db,
        register:   make(chan *Client),
        unregister: make(chan *Client),
    }
}

func (h *Hub) Run() {
    for {
        select {
        case c := <-h.register:
            h.mu.Lock()
            if old, ok := h.clients[c.UserID]; ok {
                close(old.Send)
                old.Conn.Close()
            }
            h.clients[c.UserID] = c
            h.mu.Unlock()
            h.db.Exec("UPDATE users SET is_online=true, last_seen=$1 WHERE id=$2", time.Now().UTC(), c.UserID)
            h.broadcastStatus(c.UserID, true)
            go h.sendPending(c.UserID)

        case c := <-h.unregister:
            h.mu.Lock()
            if cur, ok := h.clients[c.UserID]; ok && cur == c {
                delete(h.clients, c.UserID)
                close(c.Send)
            }
            h.mu.Unlock()
            h.db.Exec("UPDATE users SET is_online=false, is_typing=false, last_seen=$1 WHERE id=$2", time.Now().UTC(), c.UserID)
            h.broadcastStatus(c.UserID, false)
        }
    }
}

func (h *Hub) HandleWS(c *gin.Context) {
    userID := c.GetString("user_id")
    conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
    if err != nil {
        log.Printf("WebSocket upgrade error: %v", err)
        return
    }
    client := &Client{UserID: userID, Conn: conn, Send: make(chan []byte, 256)}
    h.register <- client
    go client.writePump()
    go client.readPump(h)
}

func (c *Client) readPump(h *Hub) {
    defer func() { h.unregister <- c; c.Conn.Close() }()
    for {
        _, msg, err := c.Conn.ReadMessage()
        if err != nil {
            break
        }
        var m map[string]interface{}
        if err := json.Unmarshal(msg, &m); err != nil {
            continue
        }
        m["user_id"] = c.UserID
        m["timestamp"] = time.Now().Unix()
        h.handleMessage(m)
    }
}

func (c *Client) writePump() {
    ticker := time.NewTicker(30 * time.Second)
    defer ticker.Stop()
    for {
        select {
        case msg, ok := <-c.Send:
            if !ok {
                return
            }
            if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
                return
            }
        case <-ticker.C:
            if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
                return
            }
        }
    }
}

func (h *Hub) handleMessage(m map[string]interface{}) {
    msgType, _ := m["type"].(string)
    data, _ := m["data"].(map[string]interface{})

    switch msgType {
    case "message":
        chatID, _ := data["chat_id"].(string)
        content, _ := data["content"].(string)
        receiverID, _ := data["receiver_id"].(string)
        senderID, _ := m["user_id"].(string)
        msgID := uuid.New().String()
        now := time.Now().UTC()

        resp, _ := json.Marshal(map[string]interface{}{
            "type": "message",
            "message": map[string]interface{}{
                "id": msgID, "chat_id": chatID, "sender_id": senderID,
                "content": content, "status": "sent", "created_at": now.Format(time.RFC3339),
            },
        })

        h.mu.RLock()
        receiver, receiverOnline := h.clients[receiverID]
        sender, senderOnline := h.clients[senderID]
        h.mu.RUnlock()

        if receiverOnline {
            // Entregar directo
            select {
            case receiver.Send <- resp:
                delivered, _ := json.Marshal(map[string]interface{}{
                    "type": "message",
                    "message": map[string]interface{}{
                        "id": msgID, "chat_id": chatID, "sender_id": senderID,
                        "content": content, "status": "delivered", "created_at": now.Format(time.RFC3339),
                    },
                })
                if senderOnline {
                    select {
                    case sender.Send <- delivered:
                    default:
                    }
                }
            default:
                // Buffer lleno, guardar pendiente
                h.db.Exec("INSERT INTO pending_messages (id, chat_id, sender_id, receiver_id, content, status) VALUES ($1,$2,$3,$4,$5,'pending')",
                    msgID, chatID, senderID, receiverID, content)
            }
        } else {
            // Guardar pendiente
            h.db.Exec("INSERT INTO pending_messages (id, chat_id, sender_id, receiver_id, content, status) VALUES ($1,$2,$3,$4,$5,'pending')",
                msgID, chatID, senderID, receiverID, content)
            h.db.Exec("UPDATE chats SET updated_at=$1 WHERE id=$2", now, chatID)
        }

        // Confirmar al emisor
        if senderOnline {
            sender.Send <- resp
        }

    case "typing":
        chatID, _ := data["chat_id"].(string)
        isTyping, _ := data["is_typing"].(bool)
        senderID, _ := m["user_id"].(string)

        var otherID string
        h.db.QueryRow("SELECT CASE WHEN user1_id=$1 THEN user2_id ELSE user1_id END FROM chats WHERE id=$2",
            senderID, chatID).Scan(&otherID)

        h.mu.RLock()
        if client, ok := h.clients[otherID]; ok {
            msg, _ := json.Marshal(map[string]interface{}{
                "type": "typing", "chat_id": chatID, "user_id": senderID, "typing": isTyping,
            })
            select {
            case client.Send <- msg:
            default:
            }
        }
        h.mu.RUnlock()

    case "read":
        messageID, _ := data["message_id"].(string)
        chatID, _ := data["chat_id"].(string)
        readerID, _ := m["user_id"].(string)

        h.db.Exec("DELETE FROM pending_messages WHERE id=$1", messageID)

        h.mu.RLock()
        if sender, ok := h.clients[readerID]; ok {
            msg, _ := json.Marshal(map[string]interface{}{
                "type": "read_receipt", "chat_id": chatID, "message_id": messageID, "read_by": readerID,
            })
            select {
            case sender.Send <- msg:
            default:
            }
        }
        h.mu.RUnlock()
    }
}

func (h *Hub) sendPending(userID string) {
    h.mu.RLock()
    client, isOnline := h.clients[userID]
    h.mu.RUnlock()

    if !isOnline {
        return
    }

    rows, err := h.db.Query(`
        SELECT id, chat_id, sender_id, content, created_at 
        FROM pending_messages 
        WHERE receiver_id=$1 
        ORDER BY created_at
    `, userID)
    if err != nil {
        log.Printf("Error query pending: %v", err)
        return
    }
    defer rows.Close()

    var msgIDs []string
    for rows.Next() {
        var id, chatID, senderID, content string
        var createdAt time.Time
        if err := rows.Scan(&id, &chatID, &senderID, &content, &createdAt); err != nil {
            continue
        }

        msg, _ := json.Marshal(map[string]interface{}{
            "type": "message",
            "message": map[string]interface{}{
                "id": id, "chat_id": chatID, "sender_id": senderID,
                "content": content, "status": "delivered", "created_at": createdAt.Format(time.RFC3339),
            },
        })

        select {
        case client.Send <- msg:
            msgIDs = append(msgIDs, id)
        default:
            continue
        }
    }

    // Solo eliminar los entregados exitosamente
    if len(msgIDs) > 0 {
        h.db.Exec("DELETE FROM pending_messages WHERE id = ANY($1)", pq.Array(msgIDs))
    }
}

func (h *Hub) broadcastStatus(userID string, online bool) {
    msg, _ := json.Marshal(map[string]interface{}{
        "type": "user_status", "user_id": userID, "online": online, "last_seen": time.Now().UTC().Format(time.RFC3339),
    })
    h.mu.RLock()
    defer h.mu.RUnlock()
    for _, c := range h.clients {
        if c.UserID != userID {
            select {
            case c.Send <- msg:
            default:
            }
        }
    }
}
