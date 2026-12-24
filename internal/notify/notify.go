package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"net"
	"net/textproto"
	"sync"
	"time"
)

type Recipient struct {
	ID    string
	Email string
}

type Notification struct {
	To       Recipient
	Template string
	Data     map[string]any
}

type Notifier interface {
	Send(context.Context, Notification) error
}

type LogNotifier struct {
	logger *slog.Logger
}

func NewLogNotifier(logger *slog.Logger) *LogNotifier {
	return &LogNotifier{logger: logger}
}

func (n *LogNotifier) Send(ctx context.Context, notification Notification) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if n.logger != nil {
		n.logger.Info("notification accepted by log notifier",
			"template", notification.Template,
			"recipient_id", notification.To.ID,
		)
	}
	return nil
}

type SMTPConfig struct {
	Address  string
	Host     string
	Username string
	Password string
	From     string
}

type Dispatcher struct {
	notifier    Notifier
	logger      *slog.Logger
	maxAttempts int
	baseDelay   time.Duration

	mu       sync.Mutex
	sent     map[string]struct{}
	inFlight map[string]*delivery
}

type delivery struct {
	done chan struct{}
	err  error
}

func NewDispatcher(notifier Notifier, logger *slog.Logger) (*Dispatcher, error) {
	return NewDispatcherWithPolicy(notifier, logger, 4, time.Second)
}

func NewDispatcherWithPolicy(notifier Notifier, logger *slog.Logger, maxAttempts int, baseDelay time.Duration) (*Dispatcher, error) {
	if notifier == nil {
		return nil, errors.New("notification notifier is required")
	}
	if maxAttempts < 1 || baseDelay < 0 {
		return nil, errors.New("notification retry policy is invalid")
	}
	return &Dispatcher{
		notifier:    notifier,
		logger:      logger,
		maxAttempts: maxAttempts,
		baseDelay:   baseDelay,
		sent:        make(map[string]struct{}),
		inFlight:    make(map[string]*delivery),
	}, nil
}

func (d *Dispatcher) Send(ctx context.Context, key string, notification Notification) error {
	if key == "" {
		return errors.New("notification idempotency key is required")
	}
	d.mu.Lock()
	if _, ok := d.sent[key]; ok {
		d.mu.Unlock()
		return nil
	}
	if current, ok := d.inFlight[key]; ok {
		d.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-current.done:
			return current.err
		}
	}
	current := &delivery{done: make(chan struct{})}
	d.inFlight[key] = current
	d.mu.Unlock()

	current.err = d.sendWithRetry(ctx, notification)

	d.mu.Lock()
	if current.err == nil {
		d.sent[key] = struct{}{}
	}
	delete(d.inFlight, key)
	close(current.done)
	d.mu.Unlock()
	return current.err
}

func (d *Dispatcher) sendWithRetry(ctx context.Context, notification Notification) error {
	delay := d.baseDelay
	for attempt := 1; attempt <= d.maxAttempts; attempt++ {
		if d.logger != nil {
			d.logger.Info("notification send attempted",
				"template", notification.Template,
				"recipient_id", notification.To.ID,
				"attempt", attempt,
			)
		}
		err := callNotifier(ctx, d.notifier, notification)
		if err == nil {
			if d.logger != nil {
				d.logger.Info("notification send completed",
					"template", notification.Template,
					"recipient_id", notification.To.ID,
					"attempt", attempt,
				)
			}
			return nil
		}
		retry := isRetryable(err)
		if attempt == d.maxAttempts || !retry {
			if d.logger != nil {
				d.logger.Warn("notification send failed",
					"template", notification.Template,
					"recipient_id", notification.To.ID,
					"attempt", attempt,
					"retryable", retry,
					"error_type", fmt.Sprintf("%T", err),
				)
			}
			return err
		}
		if d.logger != nil {
			d.logger.Warn("notification send will retry",
				"template", notification.Template,
				"recipient_id", notification.To.ID,
				"attempt", attempt,
				"error_type", fmt.Sprintf("%T", err),
			)
		}
		wait := delay
		if delay > 0 {
			wait += time.Duration(rand.Int63n(max(int64(delay/2), 1)))
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
		delay *= 2
	}
	return nil
}

func callNotifier(ctx context.Context, notifier Notifier, notification Notification) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("notifier panicked")
		}
	}()
	return notifier.Send(ctx, notification)
}

type temporaryError interface {
	Temporary() bool
}

func isRetryable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var networkError net.Error
	if errors.As(err, &networkError) {
		return networkError.Timeout() || networkError.Temporary()
	}
	var smtpError *textproto.Error
	if errors.As(err, &smtpError) {
		return smtpError.Code >= 400 && smtpError.Code < 500
	}
	var temporary temporaryError
	return errors.As(err, &temporary) && temporary.Temporary()
}
