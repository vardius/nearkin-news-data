package news

// FeedSpec is one catalogued source.
type FeedSpec struct {
	URL string
	// Name is how the app credits the source.
	Name string
	// Lang is the language the feed is written in; the lexicon follows it.
	Lang string
	// Countries are what the feed covers, as hints for placing its reports: a regional outlet's
	// "Kharkiv" is Kharkiv in Ukraine. Empty for world desks.
	Countries []string
	// Humanitarian marks sources about people in need rather than the fighting.
	Humanitarian bool
}

// DefaultCatalogue is the built-in source list. Every URL answered with items from GitHub's runners,
// where the hourly job runs, on 2026-09-28; a feed that dies or turns the runners away is removed
// here rather than patched around (TVN24, the Times of Israel, the Irrawaddy, Mizzima and Frontier
// Myanmar answer 403 there, and ReliefWeb an empty page).
func DefaultCatalogue() []FeedSpec {
	return []FeedSpec{
		// World desks.
		{URL: "https://feeds.bbci.co.uk/news/world/rss.xml", Name: "BBC News", Lang: "en"},
		{URL: "https://feeds.bbci.co.uk/news/world/europe/rss.xml", Name: "BBC News", Lang: "en"},
		{URL: "https://feeds.bbci.co.uk/news/world/middle_east/rss.xml", Name: "BBC News", Lang: "en"},
		{URL: "https://feeds.bbci.co.uk/news/world/asia/rss.xml", Name: "BBC News", Lang: "en"},
		{URL: "https://feeds.bbci.co.uk/news/world/africa/rss.xml", Name: "BBC News", Lang: "en"},
		{URL: "https://feeds.bbci.co.uk/news/world/latin_america/rss.xml", Name: "BBC News", Lang: "en"},
		{URL: "https://www.aljazeera.com/xml/rss/all.xml", Name: "Al Jazeera", Lang: "en"},
		{URL: "https://www.theguardian.com/world/rss", Name: "The Guardian", Lang: "en"},
		{URL: "https://www.theguardian.com/world/ukraine/rss", Name: "The Guardian", Lang: "en", Countries: []string{"UA"}},
		{URL: "https://www.theguardian.com/world/middleeast/rss", Name: "The Guardian", Lang: "en"},
		{URL: "https://rss.dw.com/rdf/rss-en-world", Name: "DW", Lang: "en"},
		{URL: "https://www.france24.com/en/rss", Name: "France 24", Lang: "en"},
		{URL: "https://feeds.npr.org/1004/rss.xml", Name: "NPR", Lang: "en"},
		{URL: "https://feeds.skynews.com/feeds/rss/world.xml", Name: "Sky News", Lang: "en"},
		{URL: "https://www.middleeasteye.net/rss", Name: "Middle East Eye", Lang: "en"},
		// People in need.
		{URL: "https://news.un.org/feed/subscribe/en/news/all/rss.xml", Name: "UN News", Lang: "en", Humanitarian: true},
		// Regional outlets, in English.
		{URL: "https://www.ukrinform.net/rss/block-lastnews", Name: "Ukrinform", Lang: "en", Countries: []string{"UA"}},
		{URL: "https://www.pravda.com.ua/eng/rss/", Name: "Ukrainska Pravda", Lang: "en", Countries: []string{"UA"}},
		{URL: "https://www.jpost.com/rss/rssfeedsfrontpage.aspx", Name: "The Jerusalem Post", Lang: "en", Countries: []string{"IL", "PS", "LB"}},
		{URL: "https://english.dvb.no/feed/", Name: "DVB", Lang: "en", Countries: []string{"MM"}},
		{URL: "https://myanmar-now.org/en/feed/", Name: "Myanmar Now", Lang: "en", Countries: []string{"MM"}},
		{URL: "https://www.dawn.com/feeds/home", Name: "Dawn", Lang: "en", Countries: []string{"PK"}},
		{URL: "https://www.taipeitimes.com/xml/index.rss", Name: "Taipei Times", Lang: "en", Countries: []string{"TW"}},
		{URL: "https://en.yna.co.kr/RSS/news.xml", Name: "Yonhap", Lang: "en", Countries: []string{"KR", "KP"}},
		{URL: "https://news.err.ee/rss", Name: "ERR News", Lang: "en", Countries: []string{"EE"}},
		{URL: "https://www.lrt.lt/en/news-in-english?rss", Name: "LRT", Lang: "en", Countries: []string{"LT"}},
		{URL: "https://notesfrompoland.com/feed/", Name: "Notes from Poland", Lang: "en", Countries: []string{"PL"}},
		// Local languages.
		{URL: "https://www.pravda.com.ua/rss/", Name: "Українська правда", Lang: "uk", Countries: []string{"UA"}},
		{URL: "https://www.ukrinform.ua/rss/block-lastnews", Name: "Укрінформ", Lang: "uk", Countries: []string{"UA"}},
		{URL: "https://feeds.bbci.co.uk/ukrainian/rss.xml", Name: "BBC News Україна", Lang: "uk", Countries: []string{"UA"}},
		{URL: "https://www.radiosvoboda.org/api/zrqiteuuir", Name: "Радіо Свобода", Lang: "uk", Countries: []string{"UA"}},
		{URL: "https://www.polsatnews.pl/rss/wszystkie.xml", Name: "Polsat News", Lang: "pl", Countries: []string{"PL"}},
		{URL: "https://www.rmf24.pl/fakty/feed", Name: "RMF24", Lang: "pl", Countries: []string{"PL"}},
		{URL: "https://www.rp.pl/rss_main", Name: "Rzeczpospolita", Lang: "pl", Countries: []string{"PL"}},
		{URL: "https://fakty.interia.pl/feed", Name: "Interia", Lang: "pl", Countries: []string{"PL"}},
		{URL: "https://feeds.bbci.co.uk/russian/rss.xml", Name: "BBC News Русская служба", Lang: "ru", Countries: []string{"RU", "UA"}},
		{URL: "https://rss.dw.com/rdf/rss-ru-all", Name: "DW на русском", Lang: "ru", Countries: []string{"RU", "UA"}},
		{URL: "https://meduza.io/rss/all", Name: "Медуза", Lang: "ru", Countries: []string{"RU", "UA"}},
		{URL: "https://feeds.bbci.co.uk/arabic/rss.xml", Name: "BBC News عربي", Lang: "ar"},
		{URL: "https://rss.dw.com/rdf/rss-ar-all", Name: "DW عربية", Lang: "ar"},
		{URL: "https://www.aljazeera.net/aljazeerarss/a7c186be-1baa-4bd4-9d80-a84db769f779/73d0e1b4-532f-45ef-b135-bfdff8b8cab9", Name: "الجزيرة", Lang: "ar"},
		{URL: "https://www.ynet.co.il/Integration/StoryRss2.xml", Name: "ynet", Lang: "he", Countries: []string{"IL", "PS", "LB"}},
		{URL: "https://rss.walla.co.il/feed/1", Name: "וואלה", Lang: "he", Countries: []string{"IL", "PS", "LB"}},
	}
}
