package infrastructure

import (
	"bufio"
	"context"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func fakeSMTP(t *testing.T) (string, <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	messages := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		fmt.Fprint(writer, "220 test ESMTP\r\n")
		writer.Flush()
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
				fmt.Fprint(writer, "250-test\r\n250 AUTH PLAIN\r\n")
			case strings.HasPrefix(command, "AUTH"):
				fmt.Fprint(writer, "235 ok\r\n")
			case strings.HasPrefix(command, "MAIL FROM"), strings.HasPrefix(command, "RCPT TO"):
				fmt.Fprint(writer, "250 ok\r\n")
			case command == "DATA":
				fmt.Fprint(writer, "354 go\r\n")
				writer.Flush()
				var message strings.Builder
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if line == ".\r\n" {
						break
					}
					message.WriteString(line)
				}
				messages <- message.String()
				fmt.Fprint(writer, "250 ok\r\n")
			case command == "QUIT":
				fmt.Fprint(writer, "221 bye\r\n")
				writer.Flush()
				return
			default:
				fmt.Fprint(writer, "250 ok\r\n")
			}
			writer.Flush()
		}
	}()
	return listener.Addr().String(), messages
}

func TestSMTPSend(t *testing.T) {
	addr, messages := fakeSMTP(t)
	mailer := SMTP{Addr: addr, Username: "user", Password: "pass", From: "noreply@example.com", FromName: "麓伴", TLS: "none"}
	if err := mailer.Send(context.Background(), "student@example.com", "123456", "login", "challenge-1"); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-messages:
		parsed, err := mail.ReadMessage(strings.NewReader(message))
		if err != nil {
			t.Fatal(err)
		}
		from, err := mail.ParseAddress(parsed.Header.Get("From"))
		if err != nil || from.Name != "麓伴" {
			t.Fatalf("unexpected sender %q: %v", parsed.Header.Get("From"), err)
		}
		subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
		if err != nil || subject != "麓伴验证码" {
			t.Fatalf("unexpected subject %q: %v", subject, err)
		}
		for _, want := range []string{"To: student@example.com", "你的麓伴验证码是 123456"} {
			if !strings.Contains(message, want) {
				t.Fatalf("message missing %q:\n%s", want, message)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SMTP message was not delivered")
	}
}
