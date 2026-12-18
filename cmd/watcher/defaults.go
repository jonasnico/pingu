package main

import "webwatcher/internal/monitor"

const (
	placeKeywords         = "Oppsal,Ellingsrud,Ellingsrudåsen,Karihaugen"
	defaultPriceThreshold = "10"
)

func defaultMonitors() []monitor.Monitor {
	return []monitor.Monitor{
		// Tech news
		{
			ConfigKey:   "kode24-nav",
			Name:        "kode24: Nav",
			URL:         "https://rss.kode24.no/",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Nav",
			IntervalSec: 300,
		},
		{
			ConfigKey:   "kode24-gjensidige",
			Name:        "kode24: Gjensidige",
			URL:         "https://rss.kode24.no/",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Gjensidige",
			IntervalSec: 300,
		},
		// Local area mentions
		{
			ConfigKey:   "vg-local",
			Name:        "VG: Oppsal / Ellingsrud / Karihaugen",
			URL:         "https://www.vg.no/rss/feed/",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      placeKeywords,
			IntervalSec: 300,
		},
		{
			ConfigKey:   "dagbladet-local",
			Name:        "Dagbladet: Oppsal / Ellingsrud / Karihaugen",
			URL:         "https://www.dagbladet.no/?lab_viewport=rss",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      placeKeywords,
			IntervalSec: 300,
		},
		{
			ConfigKey:   "aftenposten-local",
			Name:        "Aftenposten: Oppsal / Ellingsrud / Karihaugen",
			URL:         "https://www.aftenposten.no/rss",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      placeKeywords,
			IntervalSec: 300,
		},
		{
			ConfigKey:   "nrk-toppsaker-local",
			Name:        "NRK Toppsaker: Oppsal / Ellingsrud / Karihaugen",
			URL:         "https://www.nrk.no/toppsaker.rss",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      placeKeywords,
			IntervalSec: 300,
		},
		{
			ConfigKey:   "nrk-stor-oslo-local",
			Name:        "NRK Stor-Oslo: Oppsal / Ellingsrud / Karihaugen",
			URL:         "https://www.nrk.no/stor-oslo/siste.rss",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      placeKeywords,
			IntervalSec: 300,
		},
		// Gjensidige mentions
		{
			ConfigKey:   "vg-gjensidige",
			Name:        "VG: Gjensidige",
			URL:         "https://www.vg.no/rss/feed/",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Gjensidige",
			IntervalSec: 300,
		},
		{
			ConfigKey:   "dagbladet-gjensidige",
			Name:        "Dagbladet: Gjensidige",
			URL:         "https://www.dagbladet.no/?lab_viewport=rss",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Gjensidige",
			IntervalSec: 300,
		},
		{
			ConfigKey:   "aftenposten-gjensidige",
			Name:        "Aftenposten: Gjensidige",
			URL:         "https://www.aftenposten.no/rss",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Gjensidige",
			IntervalSec: 300,
		},
		{
			ConfigKey:   "nrk-toppsaker-gjensidige",
			Name:        "NRK Toppsaker: Gjensidige",
			URL:         "https://www.nrk.no/toppsaker.rss",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Gjensidige",
			IntervalSec: 300,
		},
		{
			ConfigKey:   "e24-gjensidige",
			Name:        "E24: Gjensidige",
			URL:         "https://e24.no/rss2/",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Gjensidige",
			IntervalSec: 300,
		},
		// Markets
		{
			ConfigKey:   "price-gjf",
			Name:        "Gjensidige (GJF.OL) ±" + defaultPriceThreshold + "%",
			URL:         "https://query1.finance.yahoo.com/v8/finance/chart/GJF.OL?interval=1d&range=1d",
			CheckType:   monitor.CheckPriceMove,
			Target:      defaultPriceThreshold,
			IntervalSec: 300,
		},
		{
			ConfigKey:   "price-btc",
			Name:        "Bitcoin (BTC-USD) ±" + defaultPriceThreshold + "%",
			URL:         "https://query1.finance.yahoo.com/v8/finance/chart/BTC-USD?interval=1d&range=1d",
			CheckType:   monitor.CheckPriceMove,
			Target:      defaultPriceThreshold,
			IntervalSec: 300,
		},
		{
			ConfigKey:   "price-mstr",
			Name:        "Strategy (MSTR) ±" + defaultPriceThreshold + "%",
			URL:         "https://query1.finance.yahoo.com/v8/finance/chart/MSTR?interval=1d&range=1d",
			CheckType:   monitor.CheckPriceMove,
			Target:      defaultPriceThreshold,
			IntervalSec: 300,
		},
		{
			ConfigKey:   "price-nvda",
			Name:        "Nvidia (NVDA) ±" + defaultPriceThreshold + "%",
			URL:         "https://query1.finance.yahoo.com/v8/finance/chart/NVDA?interval=1d&range=1d",
			CheckType:   monitor.CheckPriceMove,
			Target:      defaultPriceThreshold,
			IntervalSec: 300,
		},
	}
}
