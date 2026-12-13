package notifier

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"webwatcher/internal/monitor"
)

type Notifier interface {
	Send(ctx context.Context, m monitor.Monitor, prev monitor.State, res monitor.CheckResult) error
}

// LogNotifier writes state transitions to structured logs.
type LogNotifier struct {
	logger *slog.Logger
}

func NewLogNotifier(logger *slog.Logger) *LogNotifier {
	return &LogNotifier{logger: logger}
}

func (n *LogNotifier) Send(_ context.Context, m monitor.Monitor, prev monitor.State, res monitor.CheckResult) error {
	next := monitor.StateAlert
	if res.OK {
		next = monitor.StateOK
	}
	n.logger.Info("monitor state changed",
		"monitor", m.Name,
		"url", m.URL,
		"from", prev,
		"to", next,
		"value", res.Value,
		"error", res.Error,
	)
	return nil
}

// NtfyNotifier pushes state transitions to an ntfy.sh topic (or self-hosted ntfy URL).
type NtfyNotifier struct {
	endpoint string
	client   *http.Client
}

func NewNtfyNotifier(topicOrURL string) *NtfyNotifier {
	endpoint := strings.TrimSpace(topicOrURL)
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = "https://ntfy.sh/" + strings.TrimPrefix(endpoint, "/")
	}
	return &NtfyNotifier{
		endpoint: endpoint,
		client:   &http.Client{Timeout: 5 * time.Second},
	}
}

func (n *NtfyNotifier) Send(ctx context.Context, m monitor.Monitor, _ monitor.State, res monitor.CheckResult) error {
	title := fmt.Sprintf("Toot toot! %s", m.Name)
	priority := "high"
	tags := "penguin,rotating_light"
	if res.OK {
		title = fmt.Sprintf("All clear: %s", m.Name)
		priority = "default"
		tags = "penguin,white_check_mark"
	}

	detail := res.Value
	if res.Error != "" {
		detail = res.Error
	}
	link := res.Link
	if link == "" {
		link = m.URL
	}
	body := fmt.Sprintf("%s\n%s", detail, link)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.endpoint, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Title", title)
	req.Header.Set("Priority", priority)
	req.Header.Set("Tags", tags)
	if link != "" {
		req.Header.Set("Click", link)
	}

	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("ntfy returned status %d", resp.StatusCode)
	}
	return nil
}

// MultiNotifier fans out a notification to multiple notifiers.
type MultiNotifier struct {
	notifiers []Notifier
}

func NewMultiNotifier(notifiers ...Notifier) *MultiNotifier {
	return &MultiNotifier{notifiers: notifiers}
}

func (m *MultiNotifier) Send(ctx context.Context, mon monitor.Monitor, prev monitor.State, res monitor.CheckResult) error {
	var firstErr error
	for _, n := range m.notifiers {
		if err := n.Send(ctx, mon, prev, res); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
