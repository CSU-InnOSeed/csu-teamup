package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type SMS struct {
	URL, Token string
	Client     *http.Client
}

func (s SMS) Send(ctx context.Context, phone, code, purpose, challenge string) (err error) {
	ctx, span := otel.Tracer("teamup.providers").Start(ctx, "sms.send", trace.WithSpanKind(trace.SpanKindClient))
	defer func() {
		if err != nil {
			span.SetStatus(codes.Error, "sms_send_failed")
		}
		span.End()
	}()
	payload, err := json.Marshal(map[string]string{"phone": phone, "code": code, "purpose": purpose, "challenge_id": challenge})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.Token)
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("SMS gateway rejected request")
	}
	return nil
}
