package monitor

import "time"

type CheckType string

const (
	CheckUptime     CheckType = "uptime"
	CheckRSSKeyword CheckType = "rss_keyword"
	CheckPriceMove  CheckType = "price_move"
)

type State string

const (
	StateUnknown State = "unknown"
	StateOK      State = "ok"
	StateAlert   State = "alert"
)

type Monitor struct {
	ID            int64
	ConfigKey     string
	Name          string
	URL           string
	CheckType     CheckType
	Selector      string
	Target        string
	IntervalSec   int
	Enabled       bool
	LastState     State
	LastValue     string
	LastError     string
	LastLatencyMs int64
	LastCheckedAt *time.Time
	NextCheckAt   time.Time
	CreatedAt     time.Time
}

type CheckResult struct {
	ID         int64
	MonitorID  int64
	OK         bool
	StatusCode int
	LatencyMs  int64
	Value      string
	Link       string
	Error      string
	CheckedAt  time.Time
}
