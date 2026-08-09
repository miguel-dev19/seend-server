package models

type PendingMessage struct {
    ID         string `json:"id"`
    ChatID     string `json:"chat_id"`
    SenderID   string `json:"sender_id"`
    ReceiverID string `json:"receiver_id"`
    Content    string `json:"content"`
    Status     string `json:"status"`
    CreatedAt  string `json:"created_at"`
}
