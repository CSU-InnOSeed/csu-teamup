package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"csu-teamup/internal/modules/notification/domain"
	"github.com/gorilla/websocket"
)

const qqAPI = "https://api.bot.qq.com"

var errQQ = errors.New("QQ bot request failed")
var groupID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type QQBot struct {
	appID, secret string
	client        *http.Client
	mu            sync.Mutex
	token         string
	expires       time.Time
}

func NewQQBot(appID, secret string, client *http.Client) *QQBot {
	return &QQBot{appID: appID, secret: secret, client: client}
}

func (b *QQBot) AppID() string { return b.appID }

type qqResponse struct {
	Code    int         `json:"code"`
	ID      string      `json:"id"`
	URL     string      `json:"url"`
	Token   string      `json:"access_token"`
	Expires json.Number `json:"expires_in"`
}

// Never return upstream bodies, headers or URLs in diagnostics. A timeout after
// posting a message doesn't mean it was rejected. Don't send a second copy.
func (b *QQBot) request(ctx context.Context, path, token string, body any) (qqResponse, error) {
	var out qqResponse
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return out, errQQ
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, qqAPI+path, bytes.NewReader(data))
	if err != nil {
		return out, errQQ
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "QQBot "+token)
	}
	postMessage := token != "" && method == http.MethodPost
	resp, err := b.client.Do(req)
	if err != nil {
		if postMessage {
			return out, domain.ErrQQUncertain
		}
		return out, errQQ
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
	if resp.StatusCode == http.StatusUnauthorized && token != "" {
		b.mu.Lock()
		if b.token == token {
			b.token = ""
		}
		b.mu.Unlock()
	}
	switch out.Code {
	case 40034101, 40034102, 40034105, 40054002, 40054003, 40054008:
		return out, domain.QQPermissionError(out.Code)
	case 40034111:
		return out, domain.ErrQQQuiet
	case 40034120, 40034136, 40054005:
		return out, domain.ErrQQUncertain
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || out.Code != 0 {
		return out, errQQ
	}
	if postMessage && (err != nil || out.ID == "") {
		return out, domain.ErrQQUncertain
	}
	if err != nil {
		return out, errQQ
	}
	return out, nil
}

func (b *QQBot) access(ctx context.Context) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.token != "" && time.Now().Before(b.expires) {
		return b.token, nil
	}
	r, err := b.request(ctx, "/app/getAppAccessToken", "", map[string]string{"appId": b.appID, "clientSecret": b.secret})
	seconds, parseErr := strconv.Atoi(r.Expires.String())
	if err != nil || parseErr != nil || seconds <= 0 || r.Token == "" {
		return "", errQQ
	}
	b.token = r.Token
	b.expires = time.Now().Add(time.Duration(min(seconds, 7200)-60) * time.Second)
	return b.token, nil
}

func (b *QQBot) Send(ctx context.Context, group, message string) error {
	if !groupID.MatchString(group) {
		return errQQ
	}
	token, err := b.access(ctx)
	if err != nil {
		return err
	}
	_, err = b.request(ctx, "/v2/groups/"+group+"/messages", token, map[string]any{"msg_type": 0, "content": message})
	return err
}

// The gateway receives the bot token. Only allow exact QQ hosts on TLS port 443.
func validQQGateway(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "wss" || u.User != nil || u.Fragment != "" {
		return false
	}
	switch strings.TrimSuffix(strings.ToLower(u.Host), ":443") {
	case "api.bot.qq.com", "api.sgroup.qq.com":
		return true
	}
	return false
}

// Only subscribe during a binding initiated by an administrator. We don't keep
// a reader on the group or record messages. Require an exact, one-time command.
func (b *QQBot) WaitGroup(ctx context.Context, command string, ready func() error) (string, error) {
	token, err := b.access(ctx)
	if err != nil {
		return "", domain.ErrQQAccess
	}
	gateway, err := b.request(ctx, "/gateway", token, nil)
	if err != nil {
		return "", domain.ErrQQGateway
	}
	if !validQQGateway(gateway.URL) {
		return "", domain.ErrQQGatewayAddress
	}
	dial := websocket.Dialer{HandshakeTimeout: 8 * time.Second, Proxy: http.ProxyFromEnvironment}
	conn, _, err := dial.DialContext(ctx, gateway.URL, nil)
	if err != nil {
		return "", domain.ErrQQDial
	}
	// ListenReviewQQ cancels this bounded context after the confirmation message.
	// Keep the gateway session open through that send, not just until the match.
	context.AfterFunc(ctx, func() { _ = conn.Close() })
	return listenQQ(ctx, conn, token, command, ready)
}

type qqEvent struct {
	Op   int             `json:"op"`
	Seq  int64           `json:"s"`
	Type string          `json:"t"`
	Data json.RawMessage `json:"d"`
}

func listenQQ(ctx context.Context, conn *websocket.Conn, token, command string, ready func() error) (string, error) {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	conn.SetReadLimit(256 << 10)
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var hello struct {
		Op   int `json:"op"`
		Data struct {
			Interval int `json:"heartbeat_interval"`
		} `json:"d"`
	}
	if conn.ReadJSON(&hello) != nil || hello.Op != 10 || hello.Data.Interval < 1000 || hello.Data.Interval > 120000 {
		return "", errQQ
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if conn.WriteJSON(map[string]any{"op": 2, "d": map[string]any{
		"token": "QQBot " + token, "intents": 1 << 25, "shard": [2]int{0, 1},
	}}) != nil {
		return "", errQQ
	}

	interval := time.Duration(hello.Data.Interval) * time.Millisecond
	ticks := time.NewTicker(interval)
	defer ticks.Stop()
	events := make(chan qqEvent)
	var readErr error
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(events)
		for {
			var e qqEvent
			if err := conn.ReadJSON(&e); err != nil {
				readErr = err // published to the receiver by close(events)
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(2*interval + 5*time.Second))
			select {
			case events <- e:
			case <-done:
				return
			}
		}
	}()
	var seq int64
	online := false
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticks.C:
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if conn.WriteJSON(map[string]any{"op": 1, "d": seq}) != nil {
				return "", errQQ
			}
		case e, ok := <-events:
			if !ok && websocket.IsCloseError(readErr, 4014) {
				return "", domain.ErrQQIntent
			}
			if !ok || e.Op == 7 || e.Op == 9 {
				return "", errQQ
			}
			if e.Op != 0 {
				continue
			}
			seq = e.Seq
			if e.Type == "READY" && !online {
				if err := ready(); err != nil {
					return "", err
				}
				online = true
			}
			if !online || e.Type != "GROUP_AT_MESSAGE_CREATE" {
				continue
			}
			var msg struct {
				Group   string `json:"group_openid"`
				Content string `json:"content"`
			}
			if json.Unmarshal(e.Data, &msg) != nil || !groupID.MatchString(msg.Group) {
				continue
			}
			content := strings.TrimSpace(msg.Content)
			if strings.HasPrefix(content, "<@") {
				_, content, _ = strings.Cut(content, ">")
			}
			if strings.TrimPrefix(strings.TrimSpace(content), "/") == command {
				return msg.Group, nil
			}
		}
	}
}
