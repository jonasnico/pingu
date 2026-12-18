package main

import "webwatcher/internal/monitor"

const (
	placeKeywords         = "Oppsal,Ellingsrud,Ellingsrudåsen,Karihaugen"
	nsmKeywords           = "kritisk,kritiske,sårbarhet,sårbarheter,cyberangrep,cyberoperasjoner,varsel,advarsel,trussel"
	pstKeywords           = "trussel,trusselnivå,cyber,sabotasje,angrep,advarsel,varsel,kritisk"
	digdirKeywords        = "BankID,ID-porten,nedetid,utfall,feil,problemer,forstyrrelse"
	vippsKeywords         = "outage,degraded,incident,down,disruption"
	defaultPriceThreshold = "10"
	defaultIntervalSec    = 300
)

func rssWatch(key, name, url, keywords string) monitor.Monitor {
	return monitor.Monitor{
		ConfigKey:   key,
		Name:        name,
		URL:         url,
		CheckType:   monitor.CheckRSSKeyword,
		Target:      keywords,
		IntervalSec: defaultIntervalSec,
	}
}

func priceWatch(key, label, symbol string) monitor.Monitor {
	return monitor.Monitor{
		ConfigKey:   key,
		Name:        label + " (" + symbol + ") ±" + defaultPriceThreshold + "%",
		URL:         "https://query1.finance.yahoo.com/v8/finance/chart/" + symbol + "?interval=1d&range=1d",
		CheckType:   monitor.CheckPriceMove,
		Target:      defaultPriceThreshold,
		IntervalSec: defaultIntervalSec,
	}
}

func defaultMonitors() []monitor.Monitor {
	return []monitor.Monitor{
		// Tech news
		rssWatch("kode24-nav", "kode24: Nav", "https://rss.kode24.no/", "Nav"),
		rssWatch("kode24-gjensidige", "kode24: Gjensidige", "https://rss.kode24.no/", "Gjensidige"),
		rssWatch("digi-nav", "Digi.no: Nav", "https://www.digi.no/rss", "Nav"),
		rssWatch("digi-gjensidige", "Digi.no: Gjensidige", "https://www.digi.no/rss", "Gjensidige"),
		rssWatch("tu-gjensidige", "TU: Gjensidige", "https://www.tu.no/rss", "Gjensidige"),

		// Local area mentions
		rssWatch("vg-local", "VG: Oppsal / Ellingsrud / Karihaugen", "https://www.vg.no/rss/feed/", placeKeywords),
		rssWatch("dagbladet-local", "Dagbladet: Oppsal / Ellingsrud / Karihaugen", "https://www.dagbladet.no/?lab_viewport=rss", placeKeywords),
		rssWatch("aftenposten-local", "Aftenposten: Oppsal / Ellingsrud / Karihaugen", "https://www.aftenposten.no/rss", placeKeywords),
		rssWatch("nrk-toppsaker-local", "NRK Toppsaker: Oppsal / Ellingsrud / Karihaugen", "https://www.nrk.no/toppsaker.rss", placeKeywords),
		rssWatch("nrk-stor-oslo-local", "NRK Stor-Oslo: Oppsal / Ellingsrud / Karihaugen", "https://www.nrk.no/stor-oslo/siste.rss", placeKeywords),
		rssWatch("ao-local", "Avisa Oslo: Oppsal / Ellingsrud / Karihaugen", "https://www.ao.no/service/rich-rss", placeKeywords),
		rssWatch("noblad-local", "Nordstrands Blad: Oppsal / Ellingsrud / Karihaugen", "https://www.noblad.no/service/rich-rss", placeKeywords),
		rssWatch("dagsavisen-local", "Dagsavisen: Oppsal / Ellingsrud / Karihaugen", "https://www.dagsavisen.no/rss", placeKeywords),
		rssWatch("nettavisen-local", "Nettavisen: Oppsal / Ellingsrud / Karihaugen", "https://www.nettavisen.no/service/rich-rss", placeKeywords),
		rssWatch("tv2-local", "TV 2: Oppsal / Ellingsrud / Karihaugen", "https://www.tv2.no/rss/nyheter", placeKeywords),

		// Gjensidige mentions
		rssWatch("vg-gjensidige", "VG: Gjensidige", "https://www.vg.no/rss/feed/", "Gjensidige"),
		rssWatch("dagbladet-gjensidige", "Dagbladet: Gjensidige", "https://www.dagbladet.no/?lab_viewport=rss", "Gjensidige"),
		rssWatch("aftenposten-gjensidige", "Aftenposten: Gjensidige", "https://www.aftenposten.no/rss", "Gjensidige"),
		rssWatch("nrk-toppsaker-gjensidige", "NRK Toppsaker: Gjensidige", "https://www.nrk.no/toppsaker.rss", "Gjensidige"),
		rssWatch("e24-gjensidige", "E24: Gjensidige", "https://e24.no/rss2/", "Gjensidige"),
		rssWatch("dn-gjensidige", "DN: Gjensidige", "https://services.dn.no/api/feed/rss/", "Gjensidige"),
		rssWatch("nettavisen-gjensidige", "Nettavisen: Gjensidige", "https://www.nettavisen.no/service/rich-rss", "Gjensidige"),
		rssWatch("tv2-gjensidige", "TV 2: Gjensidige", "https://www.tv2.no/rss/nyheter", "Gjensidige"),
		rssWatch("dagsavisen-gjensidige", "Dagsavisen: Gjensidige", "https://www.dagsavisen.no/rss", "Gjensidige"),

		// Critical infrastructure & cyber warnings
		rssWatch("nsm-cyber", "NSM: Cybervarsler", "https://nsm.no/rss/alle-oppdateringer-fra-nsm/", nsmKeywords),
		rssWatch("pst-trussel", "PST: Trussel & varsel", "https://www.pst.no/rss", pstKeywords),
		rssWatch("digdir-bankid", "Digdir: BankID / ID-porten", "https://status.digdir.no/history.rss", digdirKeywords),
		rssWatch("vipps-status", "Vipps Status", "https://vipps.statuspage.io/history.rss", vippsKeywords),

		// Markets
		priceWatch("price-gjf", "Gjensidige", "GJF.OL"),
		priceWatch("price-btc", "Bitcoin", "BTC-USD"),
		priceWatch("price-mstr", "Strategy", "MSTR"),
		priceWatch("price-nvda", "Nvidia", "NVDA"),
	}
}
