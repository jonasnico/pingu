package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"webwatcher/internal/checker"
)

const defaultYahooChartBase = "https://query1.finance.yahoo.com/v8/finance/chart"

type chartRangeOption struct {
	Key      string
	Label    string
	Interval string
}

var chartRanges = []chartRangeOption{
	{Key: "1d", Label: "1D", Interval: "5m"},
	{Key: "5d", Label: "5D", Interval: "15m"},
	{Key: "1mo", Label: "1M", Interval: "1h"},
	{Key: "1y", Label: "1Y", Interval: "1d"},
}

type chartPoint struct {
	Time  int64   `json:"time"`
	Value float64 `json:"value"`
}

type chartViewData struct {
	Symbol     string
	Name       string
	Currency   string
	Price      string
	ChangePct  string
	IsPositive bool
	Range      string
	Ranges     []chartRangeOption
	PointsJSON string
	Error      string
}

func (s *Server) handleChart(w http.ResponseWriter, r *http.Request) {
	symbol := strings.TrimSpace(r.PathValue("symbol"))
	if !checker.IsValidSymbol(symbol) {
		http.Error(w, "invalid symbol", http.StatusBadRequest)
		return
	}

	opt := chartRanges[0]
	reqRange := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("range")))
	for _, candidate := range chartRanges {
		if candidate.Key == reqRange {
			opt = candidate
			break
		}
	}

	data := s.fetchChartData(r.Context(), symbol, opt)
	if r.Header.Get("HX-Request") == "true" {
		s.render(w, "chart_panel", data)
		return
	}
	s.render(w, "chart.html", data)
}

func (s *Server) fetchChartData(ctx context.Context, symbol string, opt chartRangeOption) chartViewData {
	data := chartViewData{
		Symbol: symbol,
		Name:   symbol,
		Range:  opt.Key,
		Ranges: chartRanges,
	}

	base := s.chartBaseURL
	if base == "" {
		base = defaultYahooChartBase
	}
	endpoint := fmt.Sprintf("%s/%s?interval=%s&range=%s",
		strings.TrimRight(base, "/"),
		url.PathEscape(symbol),
		url.QueryEscape(opt.Interval),
		url.QueryEscape(opt.Key),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		data.Error = "Invalid chart request"
		return data
	}
	req.Header.Set("User-Agent", checker.UserAgent)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		data.Error = fmt.Sprintf("Failed to load chart data: %v", err)
		return data
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data.Error = fmt.Sprintf("Chart provider returned HTTP %d", resp.StatusCode)
		return data
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		data.Error = "Failed to read chart response"
		return data
	}

	res, err := checker.ParseYahooChart(body)
	if err != nil {
		data.Error = "No chart data available for " + symbol
		return data
	}

	meta := res.Meta
	if meta.ShortName != "" {
		data.Name = meta.ShortName
	} else if meta.LongName != "" {
		data.Name = meta.LongName
	}
	data.Currency = meta.Currency

	var closes []*float64
	if len(res.Indicators.Quote) > 0 {
		closes = res.Indicators.Quote[0].Close
	}

	points := make([]chartPoint, 0, len(res.Timestamp))
	var lastTS int64
	for i, ts := range res.Timestamp {
		if i >= len(closes) || closes[i] == nil {
			continue
		}
		if len(points) > 0 && ts <= lastTS {
			continue
		}
		points = append(points, chartPoint{Time: ts, Value: *closes[i]})
		lastTS = ts
	}

	price := meta.RegularMarketPrice
	if price == 0 && len(points) > 0 {
		price = points[len(points)-1].Value
	}
	data.Price = fmt.Sprintf("%.2f", price)

	var changePct float64
	if opt.Key == "1d" {
		changePct = meta.DayChangePercent()
	} else if len(points) > 0 && points[0].Value > 0 && price > 0 {
		changePct = ((price - points[0].Value) / points[0].Value) * 100
	}
	data.ChangePct = fmt.Sprintf("%+.2f%%", changePct)
	data.IsPositive = changePct >= 0

	if len(points) == 0 {
		data.Error = "No price points returned for this range"
		return data
	}

	encoded, err := json.Marshal(points)
	if err != nil {
		data.Error = "Failed to encode chart data"
		return data
	}
	data.PointsJSON = string(encoded)
	return data
}
