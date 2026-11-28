package rest

import (
	"context"
	"io"
	"net/http/httptest"
	"testing"

	domainChat "github.com/aldinokemal/go-whatsapp-web-multidevice/domains/chat"
	"github.com/gofiber/fiber/v2"
)

type chatJIDStub struct {
	domainChat.IChatUsecase
	got string
}

func (s *chatJIDStub) GetChatMessages(_ context.Context, request domainChat.GetChatMessagesRequest) (domainChat.GetChatMessagesResponse, error) {
	s.got = request.ChatJID
	return domainChat.GetChatMessagesResponse{
		Data: []domainChat.MessageInfo{},
	}, nil
}

func TestGetChatMessagesDecodesEncodedJID(t *testing.T) {
	stub := &chatJIDStub{}
	app := fiber.New()
	InitRestChat(app, stub)

	req := httptest.NewRequest("GET", "/chat/6283845701453-1624787011%40g.us/messages", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if stub.got != "6283845701453-1624787011@g.us" {
		t.Fatalf("chat jid %q", stub.got)
	}
}
