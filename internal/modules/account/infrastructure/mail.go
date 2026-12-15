package infrastructure

import (
	"context"
	"crypto/tls"
	"csu-teamup/internal/shared"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// SMTP sends verification codes through a standard SMTP account. TLS defaults
// to "ssl" for port 465 and "starttls" for port 587, and can be set explicitly.
type SMTP struct {
	Addr     string
	Username string
	Password string
	From     string
	FromName string
	TLS      string
}

func (s SMTP) Send(ctx context.Context, email, code, purpose, challenge string) (err error) {
	subject := "麓伴验证码"
	if purpose == "reset" {
		subject = "麓伴 · 找回密码验证码"
	}
	body := fmt.Sprintf("你的麓伴验证码是 %s，5 分钟内有效。\n\n如果这不是你本人的操作，请忽略这封邮件。\n", code)
	return s.SendNotice(ctx, email, subject, body)
}

func (s SMTP) SendNotice(ctx context.Context, email, subject, body string) (err error) {
	ctx, span := otel.Tracer("teamup.providers").Start(ctx, "mail.send", trace.WithSpanKind(trace.SpanKindClient))
	defer func() {
		if err != nil {
			span.SetStatus(codes.Error, "mail_send_failed")
		}
		span.End()
	}()
	host, _, splitErr := net.SplitHostPort(s.Addr)
	if splitErr != nil {
		return splitErr
	}
	mode := s.TLS
	if mode == "" {
		switch {
		case strings.HasSuffix(s.Addr, ":465") || strings.HasSuffix(s.Addr, ":2465"):
			mode = "ssl"
		case strings.HasSuffix(s.Addr, ":587"):
			mode = "starttls"
		default:
			mode = "none"
		}
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	if mode == "ssl" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: host}}).DialContext(ctx, "tcp", s.Addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", s.Addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if mode == "starttls" {
		if err = client.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if s.Username != "" {
		if err = client.Auth(smtp.PlainAuth("", s.Username, s.Password, host)); err != nil {
			return err
		}
	}
	if err = client.Mail(s.From); err != nil {
		return err
	}
	if err = client.Rcpt(email); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	from := mail.Address{Address: s.From}
	if s.FromName != "" {
		from.Name = s.FromName
	}
	if _, err = fmt.Fprintf(writer, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s",
		from.String(), email, mime.QEncoding.Encode("UTF-8", subject), time.Now().Format(time.RFC1123Z), body); err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return errors.Join(shared.ErrMailUncertain, err)
	}
	// After DATA is accepted, a failed QUIT must not cause another delivery.
	_ = client.Quit()
	return nil
}

// LogMail writes verification codes to the application log. It is only meant
// for local development where no real mailbox is available.
type LogMail struct {
	Log *slog.Logger
}

func (l LogMail) SendNotice(ctx context.Context, _, subject, _ string) error {
	log := l.Log
	if log == nil {
		log = slog.Default()
	}
	log.InfoContext(ctx, "local notification email", "subject", subject)
	return nil
}

func (l LogMail) Send(ctx context.Context, email, code, purpose, challenge string) error {
	log := l.Log
	if log == nil {
		log = slog.Default()
	}
	log.InfoContext(ctx, "verification email", "email", email, "code", code, "purpose", purpose, "challenge_id", challenge)
	return nil
}
