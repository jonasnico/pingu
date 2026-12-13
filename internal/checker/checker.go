package checker

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"webwatcher/internal/monitor"
)

const maxBodyBytes = 2 << 20 // 2 MiB

type Checker struct {
	client *http.Client
}

func New(timeout time.Duration) *Checker {
	return &Checker{
		client: &http.Client{Timeout: timeout},
	}
}

func (c *Checker) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	start := time.Now()
	res := monitor.CheckResult{
		MonitorID: m.ID,
		CheckedAt: start.UTC(),
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
	if err != nil {
		res.Error = fmt.Sprintf("invalid request: %v", err)
		return res
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

	resp, err := c.client.Do(req)
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()

	res.StatusCode = resp.StatusCode

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		res.Error = fmt.Sprintf("read body: %v", err)
		return res
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		res.Error = fmt.Sprintf("unexpected status %d", resp.StatusCode)
		return res
	}

	switch m.CheckType {
	case monitor.CheckUptime, "":
		res.OK = true
		res.Value = fmt.Sprintf("HTTP %d", resp.StatusCode)
	case monitor.CheckRSSKeyword:
		evalRSSKeyword(&res, body, m.Target)
	case monitor.CheckPriceMove:
		evalPriceMove(&res, body, m.Target)
	default:
		res.Error = fmt.Sprintf("unsupported check type: %s", m.CheckType)
	}

	return res
}

type rssFeed struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Description string `xml:"description"`
			Link        string `xml:"link"`
		} `xml:"item"`
	} `xml:"channel"`
}

func evalRSSKeyword(res *monitor.CheckResult, body []byte, target string) {
	var feed rssFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		res.Error = fmt.Sprintf("parse rss: %v", err)
		return
	}

	var patterns []*regexp.Regexp
	for _, raw := range strings.Split(target, ",") {
		kw := strings.TrimSpace(raw)
		if kw == "" {
			continue
		}
		re, err := regexp.Compile(`(?i)(?:^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(kw) + `(?:$|[^\p{L}\p{N}_])`)
		if err != nil {
			res.Error = fmt.Sprintf("invalid keyword %q: %v", kw, err)
			return
		}
		patterns = append(patterns, re)
	}
	if len(patterns) == 0 {
		res.Error = "no keywords configured"
		return
	}

	var (
		matchedTitles []string
		firstLink     string
	)
	for _, item := range feed.Channel.Items {
		text := item.Title + " " + item.Description
		for _, re := range patterns {
			if re.MatchString(text) {
				matchedTitles = append(matchedTitles, strings.TrimSpace(item.Title))
				if firstLink == "" {
					firstLink = strings.TrimSpace(item.Link)
				}
				break
			}
		}
	}

	if len(matchedTitles) > 0 {
		res.OK = false
		res.Value = fmt.Sprintf("%d match(es): %s", len(matchedTitles), matchedTitles[0])
		res.Link = firstLink
		return
	}

	res.OK = true
	res.Value = fmt.Sprintf("No matches (%d items)", len(feed.Channel.Items))
}

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Currency                   string  `json:"currency"`
				RegularMarketPrice         float64 `json:"regularMarketPrice"`
				RegularMarketChangePercent float64 `json:"regularMarketChangePercent"`
				ChartPreviousClose         float64 `json:"chartPreviousClose"`
			} `json:"meta"`
		} `json:"result"`
	} `json:"chart"`
}

func evalPriceMove(res *monitor.CheckResult, body []byte, target string) {
	threshold, err := strconv.ParseFloat(strings.TrimSpace(target), 64)
	if err != nil || threshold <= 0 {
		threshold = 5.0
	}

	var data yahooChartResponse
	if err := json.Unmarshal(body, &data); err != nil {
		res.Error = fmt.Sprintf("parse price json: %v", err)
		return
	}
	if len(data.Chart.Result) == 0 {
		res.Error = "empty price response"
		return
	}

	meta := data.Chart.Result[0].Meta
	changePct := meta.RegularMarketChangePercent
	if changePct == 0 && meta.ChartPreviousClose > 0 && meta.RegularMarketPrice > 0 {
		changePct = ((meta.RegularMarketPrice - meta.ChartPreviousClose) / meta.ChartPreviousClose) * 100
	}

	res.Value = fmt.Sprintf("%.2f %s (%+.2f%%)", meta.RegularMarketPrice, meta.Currency, changePct)
	res.OK = math.Abs(changePct) < threshold
}
