package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"csu-teamup/internal/modules/notification/domain"
	"github.com/gorilla/websocket"
)

type qqTransport func(*http.Request) (*http.Response, error)

func (f qqTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestQQGatewayAddresses(t *testing.T) {
	for _, raw := range []string{"wss://api.sgroup.qq.com/websocket", "wss://api.bot.qq.com/websocket/", "wss://api.sgroup.qq.com:443/websocket/?v=1"} {
		if !validQQGateway(raw) {
			t.Errorf("rejected %s", raw)
		}
	}
	for _, raw := range []string{"ws://api.sgroup.qq.com", "wss://api.sgroup.qq.com.example.org", "wss://user@api.bot.qq.com", "wss://api.sgroup.qq.com:8443", "wss://other.qq.com", "invalid"} {
		if validQQGateway(raw) {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestQQActiveMessages(t *testing.T) {
	tokens, posts := 0, 0
	transport := qqTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.Host != "api.bot.qq.com" || r.Method != "POST" {
			t.Fatalf("unexpected endpoint: %s", r.URL)
		}
		var data map[string]any
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Fatal(err)
		}
		status, body := 200, `{"id":"message"}`
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			tokens++
			if data["appId"] != "123" || data["clientSecret"] != "private" || r.Header.Get("Authorization") != "" {
				t.Fatal("wrong credentials")
			}
			body = `{"access_token":"test-token","expires_in":"7200"}`
			if tokens > 1 {
				body = `{"access_token":"test-token","expires_in":7200}`
			}
		case "/v2/groups/group_A/messages":
			posts++
			if len(data) != 2 || data["msg_type"] != float64(0) || data["content"] != "提醒" || r.Header.Get("Authorization") != "QQBot test-token" {
				t.Fatal("expected plain active message")
			}
			switch posts {
			case 2:
				status, body = 401, `{"code":11264}`
			case 3:
				status, body = 403, `{"code":40034105}`
			case 4:
				status, body = 400, `{"code":40034111}`
			case 5:
				body = `{}`
			case 6:
				return nil, errors.New("sensitive upstream detail")
			}
		default:
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	bot := NewQQBot("123", "private", &http.Client{Transport: transport})
	if bot.Send(t.Context(), "../bad", "提醒") == nil {
		t.Fatal("invalid group accepted")
	}
	for i, want := range []error{nil, errQQ, domain.ErrQQPermission, domain.ErrQQQuiet, domain.ErrQQUncertain, domain.ErrQQUncertain} {
		got := bot.Send(t.Context(), "group_A", "提醒")
		if i == 2 && got != domain.QQPermissionError(40034105) {
			t.Fatal("missing QQ permission reason", got)
		}
		if !errors.Is(got, want) {
			t.Fatalf("message %d got %v want %v", i, got, want)
		}
	}
	if tokens != 2 || posts != 6 {
		t.Fatalf("tokens=%d posts=%d", tokens, posts)
	}
}

func TestQQBindOnlyOnExactMention(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		_ = c.WriteMessage(websocket.TextMessage, []byte(`{"op":10,"d":{"heartbeat_interval":45000}}`))
		var identify struct {
			Op int
			D  struct {
				Token   string
				Intents int
			}
		}
		if err := c.ReadJSON(&identify); err != nil || identify.Op != 2 || identify.D.Token != "QQBot token" || identify.D.Intents != 1<<25 {
			t.Error("identify failed")
			return
		}
		for _, packet := range []string{
			`{"op":0,"s":1,"t":"READY","d":{}}`,
			`{"op":0,"s":2,"t":"GROUP_MESSAGE_CREATE","d":{"content":"绑定 ABC","group_openid":"unrelated"}}`,
			`{"op":0,"s":3,"t":"GROUP_AT_MESSAGE_CREATE","d":{"content":"绑定 WRONG","group_openid":"wrong"}}`,
			`{"op":0,"s":4,"t":"GROUP_AT_MESSAGE_CREATE","d":{"content":" /绑定 ABC ","group_openid":"correct"}}`,
		} {
			if err := c.WriteMessage(websocket.TextMessage, []byte(packet)); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ready := false
	got, err := listenQQ(ctx, conn, "token", "绑定 ABC", func() error { ready = true; return nil })
	if err != nil || got != "correct" || !ready {
		t.Fatalf("unexpected group %s, %v", got, err)
	}
}
