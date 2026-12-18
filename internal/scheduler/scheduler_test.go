package scheduler

import (
	"testing"

	"webwatcher/internal/monitor"
)

func TestShouldNotify(t *testing.T) {
	tests := []struct {
		name      string
		checkType monitor.CheckType
		prevState monitor.State
		nextState monitor.State
		prevValue string
		nextValue string
		errMsg    string
		want      bool
	}{
		{
			name:      "rss ignores transient fetch errors like 403",
			checkType: monitor.CheckRSSKeyword,
			prevState: monitor.StateAlert,
			nextState: monitor.StateAlert,
			prevValue: "1 match(es): NAV article",
			nextValue: "",
			errMsg:    "unexpected status 403",
			want:      false,
		},
		{
			name:      "rss notifies on new matched headline even when already alerting",
			checkType: monitor.CheckRSSKeyword,
			prevState: monitor.StateAlert,
			nextState: monitor.StateAlert,
			prevValue: "1 match(es): NAV article",
			nextValue: "2 match(es): Gjensidige article",
			want:      true,
		},
		{
			name:      "rss does not repeat alert for same headline",
			checkType: monitor.CheckRSSKeyword,
			prevState: monitor.StateAlert,
			nextState: monitor.StateAlert,
			prevValue: "1 match(es): NAV article",
			nextValue: "1 match(es): NAV article",
			want:      false,
		},
		{
			name:      "rss skips alert-to-ok when old article rolls off feed",
			checkType: monitor.CheckRSSKeyword,
			prevState: monitor.StateAlert,
			nextState: monitor.StateOK,
			prevValue: "1 match(es): NAV article",
			nextValue: "No matches (20 items)",
			want:      false,
		},
		{
			name:      "price move does not notify on recovery (no all clear)",
			checkType: monitor.CheckPriceMove,
			prevState: monitor.StateAlert,
			nextState: monitor.StateOK,
			want:      false,
		},
		{
			name:      "price move notifies on pump or dump transition",
			checkType: monitor.CheckPriceMove,
			prevState: monitor.StateOK,
			nextState: monitor.StateAlert,
			want:      true,
		},
		{
			name:      "price move does not repeat while already alerting",
			checkType: monitor.CheckPriceMove,
			prevState: monitor.StateAlert,
			nextState: monitor.StateAlert,
			want:      false,
		},
		{
			name:      "uptime stays quiet on initial ok",
			checkType: monitor.CheckUptime,
			prevState: monitor.StateUnknown,
			nextState: monitor.StateOK,
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldNotify(tt.checkType, tt.prevState, tt.nextState, tt.prevValue, tt.nextValue, tt.errMsg)
			if got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
