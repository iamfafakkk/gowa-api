package chat

// Request and Response structures for chat operations

type ListChatsRequest struct {
	Limit    int    `json:"limit" query:"limit"`
	Offset   int    `json:"offset" query:"offset"`
	Search   string `json:"search" query:"search"`
	HasMedia bool   `json:"has_media" query:"has_media"`
	Archived *bool  `json:"archived" query:"archived"`
}

type ListChatsResponse struct {
	Data       []ChatInfo         `json:"data"`
	Pagination PaginationResponse `json:"pagination"`
}

type GetChatMessagesRequest struct {
	ChatJID   string  `json:"chat_jid" uri:"chat_jid"`
	Limit     int     `json:"limit" query:"limit"`
	Offset    int     `json:"offset" query:"offset"`
	StartTime *string `json:"start_time" query:"start_time"`
	EndTime   *string `json:"end_time" query:"end_time"`
	MediaOnly bool    `json:"media_only" query:"media_only"`
	IsFromMe  *bool   `json:"is_from_me" query:"is_from_me"`
	Search    string  `json:"search" query:"search"`
}

type GetChatMessagesResponse struct {
	Data       []MessageInfo      `json:"data"`
	Pagination PaginationResponse `json:"pagination"`
	ChatInfo   ChatInfo           `json:"chat_info"`
}

// Pin Chat operations
type PinChatRequest struct {
	ChatJID string `json:"chat_jid" uri:"chat_jid"`
	Pinned  bool   `json:"pinned"`
}

type PinChatResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	ChatJID string `json:"chat_jid"`
	Pinned  bool   `json:"pinned"`
}

type ChatInfo struct {
	JID                 string `json:"jid"`
	Name                string `json:"name"`
	// ContactName is the phone-book FullName when the number is saved on the device.
	ContactName string `json:"contact_name,omitempty"`
	// BizName is BusinessName, falling back to PushName when BusinessName is empty.
	BizName             string `json:"biz_name,omitempty"`
	LastMessage         string `json:"last_message,omitempty"`
	LastMessageTime     string `json:"last_message_time"`
	// LastMessageID is the SQLite id of the last stored message (for receipt lookup).
	LastMessageID string `json:"last_message_id,omitempty"`
	// IsFromMe is true when the last stored message in this chat was sent by us.
	IsFromMe bool `json:"is_from_me"`
	// LastReceipt is sent|delivered|read when IsFromMe (from local ACK store).
	LastReceipt string `json:"last_receipt,omitempty"`
	EphemeralExpiration uint32 `json:"ephemeral_expiration"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
	Archived            bool   `json:"archived"`
}

type MessageInfo struct {
	ID         string         `json:"id"`
	ChatJID    string         `json:"chat_jid"`
	SenderJID  string         `json:"sender_jid"`
	SenderName string         `json:"sender_name,omitempty"`
	Content    string         `json:"content"`
	Timestamp  string         `json:"timestamp"`
	IsFromMe   bool           `json:"is_from_me"`
	// Receipt is sent|delivered|read for outbound messages when known.
	Receipt    string         `json:"receipt,omitempty"`
	MediaType  string         `json:"media_type"`
	Reactions  []ReactionInfo `json:"reactions,omitempty"`
	// CallMetadata is JSON when media_type is "call" (incoming call log).
	CallMetadata string `json:"call_metadata,omitempty"`
	Filename     string `json:"filename"`
	URL          string `json:"url"`
	FileLength   uint64 `json:"file_length"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type PaginationResponse struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

// Disappearing Messages operations
type SetDisappearingTimerRequest struct {
	ChatJID      string `json:"chat_jid" uri:"chat_jid"`
	TimerSeconds uint32 `json:"timer_seconds"`
}

type SetDisappearingTimerResponse struct {
	Status       string `json:"status"`
	Message      string `json:"message"`
	ChatJID      string `json:"chat_jid"`
	TimerSeconds uint32 `json:"timer_seconds"`
}

// Archive Chat operations
type ArchiveChatRequest struct {
	ChatJID  string `json:"chat_jid" uri:"chat_jid"`
	Archived bool   `json:"archived"`
}

type ArchiveChatResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	ChatJID  string `json:"chat_jid"`
	Archived bool   `json:"archived"`
}
