package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"embed"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	texttemplate "text/template"
	"time"
)

//go:embed templates/*.tmpl
var templateFiles embed.FS

type SMTPNotifier struct {
	address string
	host    string
	from    *mail.Address
	auth    smtp.Auth
	html    *htmltemplate.Template
	text    *texttemplate.Template
}

func NewSMTPNotifier(config SMTPConfig) (*SMTPNotifier, error) {
	if config.Address == "" || config.Host == "" || config.From == "" {
		return nil, errors.New("SMTP address, host, and from address are required")
	}
	addressHost, portText, err := net.SplitHostPort(config.Address)
	if err != nil {
		return nil, fmt.Errorf("invalid SMTP address: %w", err)
	}
	if addressHost != config.Host || strings.ContainsAny(config.Host, "\r\n") {
		return nil, errors.New("invalid SMTP host")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("invalid SMTP port")
	}
	from, err := mail.ParseAddress(config.From)
	if err != nil || strings.ContainsAny(config.From, "\r\n") {
		return nil, errors.New("invalid SMTP from address")
	}
	html, err := htmltemplate.New("").Option("missingkey=error").ParseFS(templateFiles, "templates/*.tmpl")
	if err != nil {
		return nil, fmt.Errorf("parse HTML notification templates: %w", err)
	}
	text, err := texttemplate.New("").Option("missingkey=error").ParseFS(templateFiles, "templates/*.tmpl")
	if err != nil {
		return nil, fmt.Errorf("parse text notification templates: %w", err)
	}
	var auth smtp.Auth
	if config.Username != "" || config.Password != "" {
		if config.Username == "" || config.Password == "" {
			return nil, errors.New("SMTP username and password must both be configured")
		}
		auth = smtp.PlainAuth("", config.Username, config.Password, config.Host)
	}
	return &SMTPNotifier{
		address: config.Address,
		host:    config.Host,
		from:    from,
		auth:    auth,
		html:    html,
		text:    text,
	}, nil
}

func (n *SMTPNotifier) Send(ctx context.Context, notification Notification) error {
	if notification.To.Email == "" || strings.ContainsAny(notification.To.Email, "\r\n") {
		return errors.New("notification recipient email is invalid")
	}
	to, err := mail.ParseAddress(notification.To.Email)
	if err != nil || to.Address != notification.To.Email {
		return errors.New("notification recipient email is invalid")
	}
	subject, plainBody, htmlBody, err := n.render(notification)
	if err != nil {
		return err
	}
	message, err := composeMessage(n.from, to, subject, plainBody, htmlBody)
	if err != nil {
		return err
	}

	dialer := net.Dialer{Timeout: 10 * time.Second}
	connection, err := dialer.DialContext(ctx, "tcp", n.address)
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer connection.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := connection.SetDeadline(deadline); err != nil {
			return fmt.Errorf("set SMTP connection deadline: %w", err)
		}
	}
	client, err := smtp.NewClient(connection, n.host)
	if err != nil {
		return fmt.Errorf("start SMTP session: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: n.host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("start SMTP TLS: %w", err)
		}
	} else if !isLocalSMTPHost(n.host) {
		return errors.New("SMTP server does not support STARTTLS")
	}
	if n.auth != nil {
		if err := client.Auth(n.auth); err != nil {
			return fmt.Errorf("authenticate with SMTP server: %w", err)
		}
	}
	if err := client.Mail(n.from.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("open SMTP message body: %w", err)
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish SMTP message: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("close SMTP session: %w", err)
	}
	return nil
}

func (n *SMTPNotifier) render(notification Notification) (string, string, string, error) {
	if notification.Template != "order.confirmed" {
		return "", "", "", fmt.Errorf("unknown notification template %q", notification.Template)
	}
	var subject, plainBody, htmlBody bytes.Buffer
	if err := n.text.ExecuteTemplate(&subject, "subject", notification.Data); err != nil {
		return "", "", "", fmt.Errorf("render notification subject: %w", err)
	}
	if err := n.text.ExecuteTemplate(&plainBody, "plain", notification.Data); err != nil {
		return "", "", "", fmt.Errorf("render plain notification: %w", err)
	}
	if err := n.html.ExecuteTemplate(&htmlBody, "html", notification.Data); err != nil {
		return "", "", "", fmt.Errorf("render HTML notification: %w", err)
	}
	if strings.ContainsAny(subject.String(), "\r\n") {
		return "", "", "", errors.New("notification subject contains a newline")
	}
	return strings.TrimSpace(subject.String()), plainBody.String(), htmlBody.String(), nil
}

func composeMessage(from, to *mail.Address, subject, plainBody, htmlBody string) ([]byte, error) {
	var body bytes.Buffer
	multipartWriter := multipart.NewWriter(&body)
	headers := textproto.MIMEHeader{}
	headers.Set("From", from.String())
	headers.Set("To", to.String())
	headers.Set("Subject", mime.QEncoding.Encode("UTF-8", subject))
	headers.Set("MIME-Version", "1.0")
	headers.Set("Content-Type", "multipart/alternative; boundary="+multipartWriter.Boundary())
	var message bytes.Buffer
	for name, values := range headers {
		for _, value := range values {
			if _, err := fmt.Fprintf(&message, "%s: %s\r\n", name, value); err != nil {
				return nil, err
			}
		}
	}
	if _, err := message.WriteString("\r\n"); err != nil {
		return nil, err
	}

	for _, part := range []struct {
		contentType string
		body        string
	}{
		{"text/plain; charset=UTF-8", plainBody},
		{"text/html; charset=UTF-8", htmlBody},
	} {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Type", part.contentType)
		header.Set("Content-Transfer-Encoding", "quoted-printable")
		writer, err := multipartWriter.CreatePart(header)
		if err != nil {
			return nil, fmt.Errorf("create email body part: %w", err)
		}
		encoded := quotedprintable.NewWriter(writer)
		if _, err := io.WriteString(encoded, part.body); err != nil {
			return nil, fmt.Errorf("encode email body part: %w", err)
		}
		if err := encoded.Close(); err != nil {
			return nil, fmt.Errorf("finish email body part: %w", err)
		}
	}
	if err := multipartWriter.Close(); err != nil {
		return nil, fmt.Errorf("finish multipart email: %w", err)
	}
	if _, err := io.Copy(&message, &body); err != nil {
		return nil, fmt.Errorf("compose email: %w", err)
	}
	return message.Bytes(), nil
}

func isLocalSMTPHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
