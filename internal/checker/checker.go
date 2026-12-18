package checker

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"webwatcher/internal/monitor"
)

const (
	UserAgent             = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxBodyBytes          = 2 << 20 // 2 MiB
	defaultPriceThreshold = 10.0
	priceHysteresisFactor = 0.8
)

var validSymbolRe = regexp.MustCompile(`^[A-Za-z0-9._^=-]{1,20}$`)

// IsValidSymbol reports whether s is a safe Yahoo Finance ticker symbol.
func IsValidSymbol(s string) bool {
	return validSymbolRe.MatchString(s)
}

type Checker struct {
	client    *http.Client
	publicURL string
}

func New(timeout time.Duration) *Checker {
	return &Checker{
		client: &http.Client{Timeout: timeout},
	}
}

func (c *Checker) WithPublicURL(publicURL string) *Checker {
	c.publicURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
	return c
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
	req.Header.Set("User-Agent", UserAgent)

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
		c.evalPriceMove(&res, m, body)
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

type YahooMeta struct {
	Symbol                     string  `json:"symbol"`
	ShortName                  string  `json:"shortName"`
	LongName                   string  `json:"longName"`
	Currency                   string  `json:"currency"`
	RegularMarketPrice         float64 `json:"regularMarketPrice"`
	RegularMarketChangePercent float64 `json:"regularMarketChangePercent"`
	ChartPreviousClose         float64 `json:"chartPreviousClose"`
}

func (m YahooMeta) DayChangePercent() float64 {
	if m.RegularMarketChangePercent != 0 {
		return m.RegularMarketChangePercent
	}
	if m.ChartPreviousClose > 0 && m.RegularMarketPrice > 0 {
		return ((m.RegularMarketPrice - m.ChartPreviousClose) / m.ChartPreviousClose) * 100
	}
	return 0
}

type YahooChartResult struct {
	Meta       YahooMeta `json:"meta"`
	Timestamp  []int64   `json:"timestamp"`
	Indicators struct {
		Quote []struct {
			Close []*float64 `json:"close"`
		} `json:"quote"`
	} `json:"indicators"`
}

type yahooChartResponse struct {
	Chart struct {
		Result []YahooChartResult `json:"result"`
	} `json:"chart"`
}

func ParseYahooChart(body []byte) (YahooChartResult, error) {
	var data yahooChartResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return YahooChartResult{}, fmt.Errorf("parse price json: %w", err)
	}
	if len(data.Chart.Result) == 0 {
		return YahooChartResult{}, fmt.Errorf("empty price response")
	}
	return data.Chart.Result[0], nil
}

func (c *Checker) evalPriceMove(res *monitor.CheckResult, m monitor.Monitor, body []byte) {
	threshold, err := strconv.ParseFloat(strings.TrimSpace(m.Target), 64)
	if err != nil || threshold <= 0 {
		threshold = defaultPriceThreshold
	}

	chartRes, err := ParseYahooChart(body)
	if err != nil {
		res.Error = err.Error()
		return
	}

	meta := chartRes.Meta
	changePct := meta.DayChangePercent()

	res.Value = fmt.Sprintf("%.2f %s (%+.2f%%)", meta.RegularMarketPrice, meta.Currency, changePct)

	absChange := math.Abs(changePct)
	if m.LastState == monitor.StateAlert {
		res.OK = absChange < threshold*priceHysteresisFactor
	} else {
		res.OK = absChange < threshold
	}

	symbol := strings.TrimSpace(meta.Symbol)
	if symbol == "" {
		symbol = YahooSymbolFromURL(m.URL)
	}
	if symbol != "" && validSymbolRe.MatchString(symbol) {
		if c.publicURL != "" {
			res.Link = c.publicURL + "/chart/" + url.PathEscape(symbol)
		} else {
			res.Link = "https://finance.yahoo.com/quote/" + url.PathEscape(symbol) + "/"
		}
	}
}

// YahooSymbolFromURL extracts the ticker symbol from a Yahoo Finance chart API URL.
func YahooSymbolFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	const marker = "/finance/chart/"
	idx := strings.Index(parsed.Path, marker)
	if idx == -1 {
		return ""
	}
	rest := parsed.Path[idx+len(marker):]
	if slash := strings.IndexByte(rest, '/'); slash != -1 {
		rest = rest[:slash]
	}
	sym, err := url.PathUnescape(rest)
	if err != nil || !validSymbolRe.MatchString(sym) {
		return ""
	}
	return sym
}
