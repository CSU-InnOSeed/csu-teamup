package application

import (
	"context"
	"crypto/rand"
	"time"

	"csu-teamup/internal/shared"
)

const ticketTTL = int64(60)

// Ticket issues a short-lived, single-use WebSocket credential. Browsers
// cannot set Authorization headers on a WebSocket handshake, and placing the
// long-lived access token in a URL would leak it to logs and history.
func (s *Service) Ticket(ctx context.Context, user shared.ID) (string, int64, error) {
	if user == 0 {
		return "", 0, shared.ErrMissing
	}
	if s.Redis == nil {
		return "", 0, shared.ErrUnavailable
	}
	if err := s.limit(ctx, "chat-ticket:"+shared.Number(user), time.Minute, 30); err != nil {
		return "", 0, err
	}
	raw := rand.Text()
	if err := s.Redis.Set(ctx, s.ticketKey(raw), shared.Number(user), ticketTTL); err != nil {
		return "", 0, shared.ErrUnavailable
	}
	return raw, ticketTTL, nil
}

// ConsumeTicket atomically takes a ticket and verifies the account is still
// active. It is used by the WebSocket handshake.
func (s *Service) ConsumeTicket(ctx context.Context, raw string) (shared.ID, error) {
	if raw == "" || len(raw) > 128 || s.Redis == nil {
		return 0, shared.ErrAuth
	}
	value, err := s.Redis.Take(ctx, s.ticketKey(raw))
	if err != nil {
		return 0, shared.ErrUnavailable
	}
	id, err := shared.ParseID(value)
	if err != nil {
		return 0, shared.ErrAuth
	}
	if err := s.Account.RequireActive(s.DB.WithContext(ctx), id); err != nil {
		return 0, shared.ErrAuth
	}
	return id, nil
}

func (s *Service) ticketKey(raw string) string {
	return "teamup:chat:ticket:" + s.Cipher.Digest(raw)
}
