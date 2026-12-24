package notify

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type notifierFunc func(context.Context, Notification) error

func (f notifierFunc) Send(ctx context.Context, notification Notification) error {
	return f(ctx, notification)
}

type temporaryTestError struct{}

func (temporaryTestError) Error() string   { return "temporary failure" }
func (temporaryTestError) Temporary() bool { return true }

func TestDispatcherRetriesAndDeduplicatesSuccessfulNotification(t *testing.T) {
	var attempts atomic.Int32
	dispatcher, err := NewDispatcherWithPolicy(notifierFunc(func(context.Context, Notification) error {
		if attempts.Add(1) < 3 {
			return temporaryTestError{}
		}
		return nil
	}), slog.New(slog.NewTextHandler(&strings.Builder{}, nil)), 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	notification := Notification{Template: "order.confirmed", To: Recipient{ID: "u-1"}}
	if err := dispatcher.Send(context.Background(), "order.confirmed:o-1", notification); err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.Send(context.Background(), "order.confirmed:o-1", notification); err != nil {
		t.Fatal(err)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("notifier called %d times, want 3 including retries and deduplication", got)
	}
}

func TestDispatcherDoesNotRetryPermanentErrorsAndContainsPanics(t *testing.T) {
	var attempts atomic.Int32
	dispatcher, err := NewDispatcherWithPolicy(notifierFunc(func(context.Context, Notification) error {
		attempts.Add(1)
		return errors.New("permanent failure")
	}), nil, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.Send(context.Background(), "permanent", Notification{Template: "order.confirmed"}); err == nil {
		t.Fatal("permanent failure was reported as success")
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("permanent error was retried %d times, want once", got)
	}

	panicDispatcher, err := NewDispatcherWithPolicy(notifierFunc(func(context.Context, Notification) error {
		panic("private message content must not escape")
	}), nil, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := panicDispatcher.Send(context.Background(), "panic", Notification{Template: "order.confirmed"}); err == nil {
		t.Fatal("notifier panic was reported as success")
	}
}

func TestDispatcherDeduplicatesConcurrentSends(t *testing.T) {
	var attempts atomic.Int32
	release := make(chan struct{})
	dispatcher, err := NewDispatcherWithPolicy(notifierFunc(func(context.Context, Notification) error {
		attempts.Add(1)
		<-release
		return nil
	}), nil, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	const callers = 8
	var wg sync.WaitGroup
	errorsFound := make(chan error, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errorsFound <- dispatcher.Send(context.Background(), "same-key", Notification{Template: "order.confirmed"})
		}()
	}
	deadline := time.After(time.Second)
	for attempts.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("notifier was not called")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	close(release)
	wg.Wait()
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("concurrent deduplication made %d sends, want 1", got)
	}
}

func TestSMTPTemplatesEscapeHtmlAndPreserveAmharicPlainText(t *testing.T) {
	notifier, err := NewSMTPNotifier(SMTPConfig{
		Address: "127.0.0.1:1025",
		Host:    "127.0.0.1",
		From:    "orders@example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	subject, plain, html, err := notifier.render(Notification{
		Template: "order.confirmed",
		Data: map[string]any{
			"CustomerName": "ሰላም",
			"OrderID":      "o-123",
			"Restaurant":   `<img src=x onerror=alert(1)>`,
			"TotalETB":     "12.50",
			"Area":         "Bole",
			"Items":        []string{"Dish"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subject, "o-123") || !strings.Contains(plain, "ሰላም") ||
		!strings.Contains(plain, `<img src=x onerror=alert(1)>`) {
		t.Fatalf("plain text or subject was unexpectedly altered: %q, %q", subject, plain)
	}
	if strings.Contains(html, `<img src=x`) || !strings.Contains(html, "&lt;img") {
		t.Fatalf("HTML template did not escape untrusted text: %s", html)
	}
}

func TestSMTPNotifierSendsUtf8MultipartAlternative(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	captured := make(chan string, 1)
	serverErr := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer connection.Close()
		reader := bufio.NewReader(connection)
		writer := bufio.NewWriter(connection)
		respond := func(line string) error {
			if _, err := fmt.Fprint(writer, line+"\r\n"); err != nil {
				return err
			}
			return writer.Flush()
		}
		if err := respond("220 local capture"); err != nil {
			serverErr <- err
			return
		}
		var raw strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				serverErr <- err
				return
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO "), strings.HasPrefix(command, "HELO "):
				err = respond("250 local capture")
			case strings.HasPrefix(command, "MAIL FROM:"), strings.HasPrefix(command, "RCPT TO:"):
				err = respond("250 accepted")
			case command == "DATA":
				err = respond("354 send message")
				if err == nil {
					for {
						line, err = reader.ReadString('\n')
						if err != nil {
							serverErr <- err
							return
						}
						if line == ".\r\n" {
							break
						}
						raw.WriteString(line)
					}
					err = respond("250 queued")
					captured <- raw.String()
				}
			case command == "QUIT":
				_ = respond("221 bye")
				serverErr <- nil
				return
			default:
				err = respond("250 ok")
			}
			if err != nil {
				serverErr <- err
				return
			}
		}
	}()

	notifier, err := NewSMTPNotifier(SMTPConfig{
		Address: listener.Addr().String(),
		Host:    "127.0.0.1",
		From:    "Addis Eats <orders@example.test>",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err = notifier.Send(ctx, Notification{
		To:       Recipient{ID: "u-1", Email: "customer@example.test"},
		Template: "order.confirmed",
		Data: map[string]any{
			"CustomerName": "ሰላም",
			"OrderID":      "o-123",
			"Restaurant":   `<script>alert(1)</script>`,
			"TotalETB":     "12.50",
			"Area":         "Bole",
			"Items":        []string{"Dish"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-serverErr:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("SMTP capture server did not finish")
	}
	raw := <-captured
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("Content-Type = %q, err=%v", message.Header.Get("Content-Type"), err)
	}
	parts := multipart.NewReader(message.Body, params["boundary"])
	var plain, html string
	for index := 0; index < 2; index++ {
		part, err := parts.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(quotedprintable.NewReader(part))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(part.Header.Get("Content-Type"), "text/plain") {
			plain = string(content)
		} else if strings.HasPrefix(part.Header.Get("Content-Type"), "text/html") {
			html = string(content)
		}
	}
	if !strings.Contains(plain, "ሰላም") || !strings.Contains(plain, "<script>") {
		t.Fatalf("plain MIME body did not preserve UTF-8 text: %s", plain)
	}
	if strings.Contains(html, "<script>") || !strings.Contains(html, "&lt;script&gt;") {
		t.Fatalf("HTML MIME body did not escape untrusted content: %s", html)
	}
	if message.Header.Get("Subject") == "" {
		t.Fatal("SMTP message has no subject")
	}
}
