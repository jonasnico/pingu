package notifier

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"webwatcher/internal/monitor"
)

func TestNtfyNotifierSend(t *testing.T) {
	var gotTitle, gotPriority, gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTitle = r.Header.Get("Title")
		gotPriority = r.Header.Get("Priority")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewNtfyNotifier(srv.URL)
	err := n.Send(context.Background(), monitor.Monitor{
		Name: "Strategy (MSTR) ±5%",
		URL:  "https://example.com/mstr",
	}, monitor.StateOK, monitor.CheckResult{
		OK:    false,
		Value: "60.16 USD (-6.48%)",
	})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}
	if gotTitle != "Toot toot! Strategy (MSTR) ±5%" {
		t.Fatalf("got title %q", gotTitle)
	}
	if gotPriority != "high" {
		t.Fatalf("got priority %q, want high", gotPriority)
	}
	if !strings.Contains(gotBody, "60.16 USD (-6.48%)") {
		t.Fatalf("unexpected body: %q", gotBody)
	}
}
