package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	domainChat "github.com/aldinokemal/go-whatsapp-web-multidevice/domains/chat"
	domainChatStorage "github.com/aldinokemal/go-whatsapp-web-multidevice/domains/chatstorage"
	"github.com/aldinokemal/go-whatsapp-web-multidevice/infrastructure/whatsapp"
	pkgError "github.com/aldinokemal/go-whatsapp-web-multidevice/pkg/error"
	"github.com/aldinokemal/go-whatsapp-web-multidevice/pkg/utils"
	"github.com/aldinokemal/go-whatsapp-web-multidevice/validations"
	"github.com/sirupsen/logrus"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/types"
)

type serviceChat struct {
	chatStorageRepo domainChatStorage.IChatStorageRepository
}

func NewChatService(chatStorageRepo domainChatStorage.IChatStorageRepository) domainChat.IChatUsecase {
	return &serviceChat{
		chatStorageRepo: chatStorageRepo,
	}
}

// chatDisplayName returns a human-readable name for a chat, falling back to a
// JID-derived label when the stored name is empty. Some chats are persisted
// before a pushname/group subject is known (or with stale empty names), which
// otherwise surfaces as a blank "name" in the chat list and makes the sender
// impossible to identify (issue #675). The fallback mirrors the storage-layer
// convention in GetChatNameWithPushName: "Status" for status@broadcast, phone
// number for 1:1, "Group <id>" / "Newsletter <id>" for those address spaces.
func placeholderGroupName(jid, name string) bool {
	if !utils.IsGroupJID(jid) {
		return false
	}
	name = strings.TrimSpace(name)
	user := utils.ExtractPhoneFromJID(jid)
	return name == "" || name == user || name == "Group "+user
}

// resolveChatName replaces the stored "Group <id>" placeholder with the WhatsApp subject.
func resolveChatName(ctx context.Context, repo domainChatStorage.IChatStorageRepository, chat *domainChatStorage.Chat) string {
	if chat == nil {
		return ""
	}
	name := strings.TrimSpace(chat.Name)
	if !placeholderGroupName(chat.JID, name) {
		return chatDisplayName(chat.JID, name)
	}
	subject := groupSubject(ctx, chat.JID)
	if subject == "" {
		return chatDisplayName(chat.JID, name)
	}
	chat.Name = subject
	if err := repo.StoreChat(chat); err != nil {
		logrus.WithError(err).WithField("chat_jid", chat.JID).Debug("failed to store group subject")
	}
	return subject
}

func groupSubject(ctx context.Context, groupJID string) string {
	client := whatsapp.ClientFromContext(ctx)
	if client == nil {
		return ""
	}
	jid, err := types.ParseJID(groupJID)
	if err != nil {
		return ""
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	info, err := client.GetGroupInfo(lookupCtx, jid)
	if err != nil || info == nil {
		return ""
	}
	return strings.TrimSpace(info.Name)
}

func lastMessageSummary(repo domainChatStorage.IChatStorageRepository, deviceID, chatJID string) (preview string, isFromMe bool, messageID, receipt string) {
	if deviceID == "" || chatJID == "" {
		return "", false, "", ""
	}
	messages, err := repo.GetMessages(&domainChatStorage.MessageFilter{
		DeviceID: deviceID,
		ChatJID:  chatJID,
		Limit:    1,
	})
	if err != nil || len(messages) == 0 || messages[0] == nil {
		return "", false, "", ""
	}
	msg := messages[0]
	receipt = ""
	if msg.IsFromMe {
		receipt = "sent"
		if statuses, err := repo.GetMessageReceipts(deviceID, []string{msg.ID}); err == nil {
			if status := statuses[msg.ID]; status != "" {
				receipt = status
			}
		}
	}
	return previewText(msg), msg.IsFromMe, msg.ID, receipt
}

func previewText(message *domainChatStorage.Message) string {
	if message == nil {
		return ""
	}
	if text := strings.TrimSpace(message.Content); text != "" {
		text = strings.Join(strings.Fields(text), " ")
		runes := []rune(text)
		if len(runes) > 80 {
			return string(runes[:80]) + "..."
		}
		return text
	}
	switch message.MediaType {
	case "image":
		return "Gambar"
	case "video":
		return "Video"
	case "audio", "ptt", "voice":
		return "Audio"
	case "document":
		return "Dokumen"
	case "sticker":
		return "Stiker"
	case "call":
		return "Panggilan"
	default:
		return strings.TrimSpace(message.MediaType)
	}
}

func chatDisplayName(jid, name string) string {
	if name != "" {
		return name
	}
	// Mirror the storage-layer contract (GetChatNameWithPushNameByDevice):
	// status@broadcast is always titled "Status", never its lowercase JID local part.
	if jid == "status@broadcast" {
		return "Status"
	}
	user := utils.ExtractPhoneFromJID(jid)
	switch {
	case utils.IsGroupJID(jid):
		return "Group " + user
	case strings.HasSuffix(jid, "@newsletter"):
		return "Newsletter " + user
	default:
		return user
	}
}

func (service serviceChat) ListChats(ctx context.Context, request domainChat.ListChatsRequest) (response domainChat.ListChatsResponse, err error) {
	if err = validations.ValidateListChats(ctx, &request); err != nil {
		return response, err
	}

	deviceID := deviceIDFromContext(ctx)
	// Create filter from request
	filter := &domainChatStorage.ChatFilter{
		DeviceID:   deviceID,
		Limit:      request.Limit,
		Offset:     request.Offset,
		SearchName: request.Search,
		HasMedia:   request.HasMedia,
		IsArchived: request.Archived,
	}

	// Get chats from storage
	chats, err := service.chatStorageRepo.GetChats(filter)
	if err != nil {
		logrus.WithError(err).Error("Failed to get chats from storage")
		return response, err
	}

	// Get total count for pagination (with same filters for accuracy)
	totalCount, err := service.chatStorageRepo.GetFilteredChatCount(filter)
	if err != nil {
		logrus.WithError(err).Error("Failed to get total chat count")
		// Continue with partial data
		totalCount = 0
	}

	// Convert entities to domain objects
	chatInfos := make([]domainChat.ChatInfo, 0, len(chats))
	for _, chat := range chats {
		contactName, bizName := contactNameParts(ctx, chat.JID)
		lastMessage, lastFromMe, lastMessageID, lastReceipt := lastMessageSummary(service.chatStorageRepo, deviceID, chat.JID)
		chatInfo := domainChat.ChatInfo{
			JID:                 chat.JID,
			Name:                resolveChatName(ctx, service.chatStorageRepo, chat),
			ContactName:         contactName,
			BizName:             bizName,
			LastMessage:         lastMessage,
			LastMessageTime:     chat.LastMessageTime.Format(time.RFC3339),
			LastMessageID:       lastMessageID,
			IsFromMe:            lastFromMe,
			LastReceipt:         lastReceipt,
			EphemeralExpiration: chat.EphemeralExpiration,
			CreatedAt:           chat.CreatedAt.Format(time.RFC3339),
			UpdatedAt:           chat.UpdatedAt.Format(time.RFC3339),
			Archived:            chat.Archived,
		}
		chatInfos = append(chatInfos, chatInfo)
	}

	// Create pagination response
	pagination := domainChat.PaginationResponse{
		Limit:  request.Limit,
		Offset: request.Offset,
		Total:  int(totalCount),
	}

	response.Data = chatInfos
	response.Pagination = pagination

	logrus.WithFields(logrus.Fields{
		"total_chats": len(chatInfos),
		"limit":       request.Limit,
		"offset":      request.Offset,
	}).Info("Listed chats successfully")

	return response, nil
}

func (service serviceChat) GetChatMessages(ctx context.Context, request domainChat.GetChatMessagesRequest) (response domainChat.GetChatMessagesResponse, err error) {
	if err = validations.ValidateGetChatMessages(ctx, &request); err != nil {
		return response, err
	}

	deviceID := deviceIDFromContext(ctx)
	if deviceID == "" {
		return response, fmt.Errorf("device identification required")
	}

	chat, err := service.chatStorageRepo.GetChatByDevice(deviceID, request.ChatJID)
	if err != nil {
		logrus.WithError(err).WithField("chat_jid", request.ChatJID).Error("Failed to get chat info")
		return response, err
	}
	if chat == nil {
		// The chat row has not been persisted for this device yet — e.g. a
		// conversation that has only just started, or messages received
		// before the chat record was upserted. Returning an error here makes
		// the endpoint respond with HTTP 500 for what is really an empty
		// chat, so callers that poll a not-yet-stored conversation get a
		// hard failure instead of an empty list. Treat it as "no messages
		// yet" and return a valid empty response instead.
		response.Data = make([]domainChat.MessageInfo, 0)
		response.Pagination = domainChat.PaginationResponse{
			Limit:  request.Limit,
			Offset: request.Offset,
			Total:  0,
		}
		contactName, bizName := contactNameParts(ctx, request.ChatJID)
		response.ChatInfo = domainChat.ChatInfo{
			JID:         request.ChatJID,
			Name:        chatDisplayName(request.ChatJID, ""),
			ContactName: contactName,
			BizName:     bizName,
		}
		return response, nil
	}

	// Create message filter from request
	filter := &domainChatStorage.MessageFilter{
		ChatJID:   request.ChatJID,
		Limit:     request.Limit,
		Offset:    request.Offset,
		MediaOnly: request.MediaOnly,
		IsFromMe:  request.IsFromMe,
	}

	// Parse time filters if provided
	if request.StartTime != nil && *request.StartTime != "" {
		startTime, err := time.Parse(time.RFC3339, *request.StartTime)
		if err != nil {
			return response, fmt.Errorf("invalid start_time format: %v", err)
		}
		filter.StartTime = &startTime
	}

	if request.EndTime != nil && *request.EndTime != "" {
		endTime, err := time.Parse(time.RFC3339, *request.EndTime)
		if err != nil {
			return response, fmt.Errorf("invalid end_time format: %v", err)
		}
		filter.EndTime = &endTime
	}

	// Get messages from storage
	var messages []*domainChatStorage.Message
	if request.Search != "" {
		// Use search functionality if search query is provided
		messages, err = service.chatStorageRepo.SearchMessages(deviceID, request.ChatJID, request.Search, request.Limit)
		if err != nil {
			logrus.WithError(err).WithField("chat_jid", request.ChatJID).Error("Failed to search messages")
			return response, err
		}
	} else {
		// Use regular filter with device_id for data isolation
		filter.DeviceID = deviceID
		messages, err = service.chatStorageRepo.GetMessages(filter)
		if err != nil {
			logrus.WithError(err).WithField("chat_jid", request.ChatJID).Error("Failed to get messages")
			return response, err
		}
	}

	// Get total message count for pagination
	totalCount, err := service.chatStorageRepo.GetChatMessageCount(request.ChatJID)
	if err != nil {
		logrus.WithError(err).WithField("chat_jid", request.ChatJID).Error("Failed to get message count")
		// Continue with partial data
		totalCount = 0
	}

	outboundIDs := make([]string, 0, len(messages))
	for _, message := range messages {
		if message != nil && message.IsFromMe {
			outboundIDs = append(outboundIDs, message.ID)
		}
	}
	receipts, err := service.chatStorageRepo.GetMessageReceipts(deviceID, outboundIDs)
	if err != nil {
		logrus.WithError(err).WithField("chat_jid", request.ChatJID).Warn("Failed to load message receipts")
		receipts = map[string]string{}
	}

	// Convert entities to domain objects
	messageInfos := make([]domainChat.MessageInfo, 0, len(messages))
	senderNames := make(map[string]string, len(messages))
	for _, message := range messages {
		senderName, seen := senderNames[message.Sender]
		if !seen {
			senderName = groupSenderName(ctx, service.chatStorageRepo, deviceID, chat.JID, message)
			senderNames[message.Sender] = senderName
		}
		messageInfo := domainChat.MessageInfo{
			ID:           message.ID,
			ChatJID:      message.ChatJID,
			SenderJID:    message.Sender,
			SenderName:   senderName,
			Content:      message.Content,
			Timestamp:    message.Timestamp.Format(time.RFC3339),
			IsFromMe:     message.IsFromMe,
			MediaType:    message.MediaType,
			CallMetadata: message.CallMetadata,
			Filename:     message.Filename,
			URL:          message.URL,
			FileLength:   message.FileLength,
			CreatedAt:    message.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    message.UpdatedAt.Format(time.RFC3339),
		}
		if message.IsFromMe {
			if status := receipts[message.ID]; status != "" {
				messageInfo.Receipt = status
			} else {
				messageInfo.Receipt = "sent"
			}
		}
		if len(message.Reactions) > 0 {
			messageInfo.Reactions = make([]domainChat.ReactionInfo, 0, len(message.Reactions))
			for _, reaction := range message.Reactions {
				messageInfo.Reactions = append(messageInfo.Reactions, domainChat.ReactionInfo{
					Emoji:     reaction.Emoji,
					SenderJID: reaction.ReactorJID,
					IsFromMe:  reaction.IsFromMe,
					Timestamp: reaction.Timestamp.Format(time.RFC3339),
				})
			}
		}
		messageInfos = append(messageInfos, messageInfo)
	}

	// Create chat info for response
	contactName, bizName := contactNameParts(ctx, chat.JID)
	chatInfo := domainChat.ChatInfo{
		JID:                 chat.JID,
		Name:                resolveChatName(ctx, service.chatStorageRepo, chat),
		ContactName:         contactName,
		BizName:             bizName,
		LastMessageTime:     chat.LastMessageTime.Format(time.RFC3339),
		EphemeralExpiration: chat.EphemeralExpiration,
		CreatedAt:           chat.CreatedAt.Format(time.RFC3339),
		UpdatedAt:           chat.UpdatedAt.Format(time.RFC3339),
		Archived:            chat.Archived,
	}

	// Create pagination response
	pagination := domainChat.PaginationResponse{
		Limit:  request.Limit,
		Offset: request.Offset,
		Total:  int(totalCount),
	}

	response.Data = messageInfos
	response.Pagination = pagination
	response.ChatInfo = chatInfo

	logrus.WithFields(logrus.Fields{
		"chat_jid":       request.ChatJID,
		"total_messages": len(messageInfos),
		"limit":          request.Limit,
		"offset":         request.Offset,
	}).Info("Retrieved chat messages successfully")

	return response, nil
}

// groupSenderName is the label above an incoming group bubble.
// The name saved on the phone (address book) wins. The 1:1 chat name, then the
// sender's own WhatsApp push name, are only used when the phone has no saved name.
func groupSenderName(ctx context.Context, repo domainChatStorage.IChatStorageRepository, deviceID, chatJID string, message *domainChatStorage.Message) string {
	if message == nil || message.IsFromMe || !strings.HasSuffix(chatJID, "@g.us") {
		return ""
	}
	sender := strings.TrimSpace(message.Sender)
	if sender == "" || strings.HasSuffix(sender, "@g.us") {
		return ""
	}
	user := strings.Split(sender, "@")[0]
	if name := addressBookName(ctx, sender); name != "" && name != user {
		return name
	}
	contact, err := repo.GetChatByDevice(deviceID, sender)
	if err == nil && contact != nil {
		if name := usableSenderName(contact.Name, user); name != "" {
			return name
		}
	}
	if name := contactPushName(ctx, sender); name != "" && name != user {
		return name
	}
	return ""
}

func usableSenderName(name, user string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == user || strings.HasPrefix(name, "Group ") || strings.HasPrefix(name, "Newsletter ") {
		return ""
	}
	return name
}

// addressBookName is the contact name saved on the phone, not the name the person set on WhatsApp.
func addressBookName(ctx context.Context, sender string) string {
	client := whatsapp.ClientFromContext(ctx)
	jid, ok := senderLookupJID(sender)
	if !ok {
		return ""
	}
	if name := savedPhoneName(ctx, client, jid); name != "" {
		return name
	}
	if lid := utils.ResolvePhoneToLID(ctx, jid, client); !lid.IsEmpty() {
		return savedPhoneName(ctx, client, lid)
	}
	return ""
}

func contactPushName(ctx context.Context, sender string) string {
	client := whatsapp.ClientFromContext(ctx)
	jid, ok := senderLookupJID(sender)
	if !ok || client == nil {
		return ""
	}
	if name := contactDisplayName(ctx, client, jid); name != "" {
		return name
	}
	if lid := utils.ResolvePhoneToLID(ctx, jid, client); !lid.IsEmpty() {
		return contactDisplayName(ctx, client, lid)
	}
	return ""
}

func senderLookupJID(sender string) (types.JID, bool) {
	jid, err := types.ParseJID(sender)
	if err != nil || jid.IsEmpty() {
		return types.JID{}, false
	}
	return jid, true
}

func savedPhoneName(ctx context.Context, client *whatsmeow.Client, jid types.JID) string {
	if client == nil || client.Store == nil || client.Store.Contacts == nil || jid.IsEmpty() {
		return ""
	}
	contact, err := client.Store.Contacts.GetContact(ctx, jid)
	if err != nil || !contact.Found {
		return ""
	}
	if name := strings.TrimSpace(contact.FullName); name != "" {
		return name
	}
	return strings.TrimSpace(contact.FirstName)
}

// contactNameParts returns phone-book FullName and BusinessName (PushName fallback)
// for 1:1 chats so callers can prefer saved contacts over biz/push names.
func contactNameParts(ctx context.Context, chatJID string) (contactName, bizName string) {
	if chatJID == "" || utils.IsGroupJID(chatJID) || strings.HasSuffix(chatJID, "@broadcast") || strings.HasSuffix(chatJID, "@newsletter") {
		return "", ""
	}
	client := whatsapp.ClientFromContext(ctx)
	jid, ok := senderLookupJID(chatJID)
	if !ok || client == nil || client.Store == nil || client.Store.Contacts == nil {
		return "", ""
	}
	contact, err := client.Store.Contacts.GetContact(ctx, jid)
	if err != nil || !contact.Found {
		if lid := utils.ResolvePhoneToLID(ctx, jid, client); !lid.IsEmpty() {
			contact, err = client.Store.Contacts.GetContact(ctx, lid)
			if err != nil || !contact.Found {
				return "", ""
			}
		} else {
			return "", ""
		}
	}
	contactName = strings.TrimSpace(contact.FullName)
	if contactName == "" {
		contactName = strings.TrimSpace(contact.FirstName)
	}
	bizName = strings.TrimSpace(contact.BusinessName)
	if bizName == "" {
		bizName = strings.TrimSpace(contact.PushName)
	}
	return contactName, bizName
}

func deviceIDFromContext(ctx context.Context) string {
	if inst, ok := whatsapp.DeviceFromContext(ctx); ok && inst != nil {
		if jid := inst.JID(); jid != "" {
			return jid
		}
		return inst.ID()
	}
	return ""
}

func (service serviceChat) PinChat(ctx context.Context, request domainChat.PinChatRequest) (response domainChat.PinChatResponse, err error) {
	if err = validations.ValidatePinChat(ctx, &request); err != nil {
		return response, err
	}

	client := whatsapp.ClientFromContext(ctx)
	if client == nil {
		return response, pkgError.ErrWaCLI
	}

	// Validate JID and ensure connection
	targetJID, err := utils.ValidateJidWithLogin(client, request.ChatJID)
	if err != nil {
		return response, err
	}

	// Build pin patch using whatsmeow's BuildPin
	patchInfo := appstate.BuildPin(targetJID, request.Pinned)

	// Send app state update
	if err = client.SendAppState(ctx, patchInfo); err != nil {
		logrus.WithError(err).WithFields(logrus.Fields{
			"chat_jid": request.ChatJID,
			"pinned":   request.Pinned,
		}).Error("Failed to send pin chat app state")
		return response, err
	}

	// Build response
	response.Status = "success"
	response.ChatJID = request.ChatJID
	response.Pinned = request.Pinned

	if request.Pinned {
		response.Message = "Chat pinned successfully"
	} else {
		response.Message = "Chat unpinned successfully"
	}

	logrus.WithFields(logrus.Fields{
		"chat_jid": request.ChatJID,
		"pinned":   request.Pinned,
	}).Info("Chat pin operation completed successfully")

	return response, nil
}

func (service serviceChat) SetDisappearingTimer(ctx context.Context, request domainChat.SetDisappearingTimerRequest) (response domainChat.SetDisappearingTimerResponse, err error) {
	if err = validations.ValidateSetDisappearingTimer(ctx, &request); err != nil {
		return response, err
	}

	client := whatsapp.ClientFromContext(ctx)
	if client == nil {
		return response, pkgError.ErrWaCLI
	}

	// Validate JID and ensure connection
	targetJID, err := utils.ValidateJidWithLogin(client, request.ChatJID)
	if err != nil {
		return response, err
	}

	// Set disappearing timer using whatsmeow
	if err = client.SetDisappearingTimer(ctx, targetJID, time.Duration(request.TimerSeconds)*time.Second, time.Now()); err != nil {
		logrus.WithError(err).WithFields(logrus.Fields{
			"chat_jid":      request.ChatJID,
			"timer_seconds": request.TimerSeconds,
		}).Error("Failed to set disappearing timer")
		return response, err
	}

	// Update local storage immediately for consistency
	if existingChat, _ := service.chatStorageRepo.GetChatByDevice(deviceIDFromContext(ctx), request.ChatJID); existingChat != nil {
		existingChat.EphemeralExpiration = request.TimerSeconds
		_ = service.chatStorageRepo.StoreChat(existingChat)
	}

	// Build response
	response.Status = "success"
	response.ChatJID = request.ChatJID
	response.TimerSeconds = request.TimerSeconds

	if request.TimerSeconds == 0 {
		response.Message = "Disappearing messages disabled"
	} else {
		response.Message = fmt.Sprintf("Disappearing messages set to %d seconds", request.TimerSeconds)
	}

	logrus.WithFields(logrus.Fields{
		"chat_jid":      request.ChatJID,
		"timer_seconds": request.TimerSeconds,
	}).Info("Disappearing timer set successfully")

	return response, nil
}

func (service serviceChat) ArchiveChat(ctx context.Context, request domainChat.ArchiveChatRequest) (response domainChat.ArchiveChatResponse, err error) {
	if err = validations.ValidateArchiveChat(ctx, &request); err != nil {
		return response, err
	}

	client := whatsapp.ClientFromContext(ctx)
	if client == nil {
		return response, pkgError.ErrWaCLI
	}

	// Validate JID and ensure connection
	targetJID, err := utils.ValidateJidWithLogin(client, request.ChatJID)
	if err != nil {
		return response, err
	}

	// Build archive patch using whatsmeow's BuildArchive
	patchInfo := appstate.BuildArchive(targetJID, request.Archived, time.Now(), nil)

	// Send app state update
	if err = client.SendAppState(ctx, patchInfo); err != nil {
		logrus.WithError(err).WithFields(logrus.Fields{
			"chat_jid": request.ChatJID,
			"archived": request.Archived,
		}).Error("Failed to send archive chat app state")
		return response, err
	}

	// Build response
	response.Status = "success"
	response.ChatJID = request.ChatJID
	response.Archived = request.Archived

	if request.Archived {
		response.Message = "Chat archived successfully"
	} else {
		response.Message = "Chat unarchived successfully"
	}

	// Update local storage immediately for consistency
	if existingChat, _ := service.chatStorageRepo.GetChatByDevice(deviceIDFromContext(ctx), request.ChatJID); existingChat != nil {
		existingChat.Archived = request.Archived
		_ = service.chatStorageRepo.StoreChat(existingChat)
	}

	logrus.WithFields(logrus.Fields{
		"chat_jid": request.ChatJID,
		"archived": request.Archived,
	}).Info("Chat archive operation completed successfully")

	return response, nil
}
