package news

import (
	"strings"
	"testing"
	"time"
)

const rssFixture = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:atom="http://www.w3.org/2005/Atom">
  <channel>
    <title>Example Crypto News</title>
    <atom:link href="https://example.test/rss" rel="self" type="application/rss+xml"/>
    <item>
      <title><![CDATA[Bitcoin surges to record high as ETF inflows soar]]></title>
      <link>https://example.test/btc-record</link>
      <guid isPermaLink="false">abc-123</guid>
      <pubDate>Wed, 02 Sep 2026 21:24:26 +0000</pubDate>
      <description><![CDATA[<p>Spot <b>ETF</b> demand &amp; institutional buying lift the price.</p>]]></description>
      <dc:description/>
      <content:encoded/>
    </item>
    <item>
      <title>&#8216;Halted&#8217;: Exchange freezes withdrawals after hack</title>
      <guid isPermaLink="true">https://example.test/exchange-hack</guid>
      <dc:date>2026-09-02T20:00:00Z</dc:date>
      <content:encoded><![CDATA[Users report frozen accounts.]]></content:encoded>
    </item>
    <item>
      <title>Undated item</title>
      <link><![CDATA[https://example.test/undated?utm_source=rss]]></link>
    </item>
  </channel>
</rss>`

const atomFixture = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Example Atom Feed</title>
  <link href="https://example.test/" rel="alternate"/>
  <entry>
    <title>Solana rallies on upgrade news</title>
    <link rel="self" href="https://example.test/atom/1.xml"/>
    <link rel="alternate" href="https://example.test/sol-rally"/>
    <id>urn:uuid:1</id>
    <published>2026-09-02T18:30:00+02:00</published>
    <updated>2026-09-02T19:00:00+02:00</updated>
    <summary type="html">&lt;p&gt;Validators &lt;i&gt;upgrade&lt;/i&gt; smoothly.&lt;/p&gt;</summary>
  </entry>
  <entry>
    <title>Regulator sues lender</title>
    <id>https://example.test/lender-lawsuit</id>
    <updated>2026-09-01T09:15:00Z</updated>
    <content type="html"><![CDATA[<p>The lawsuit alleges fraud.</p>]]></content>
  </entry>
</feed>`

func TestParseRSS(t *testing.T) {
	feed, err := Parse(strings.NewReader(rssFixture))
	if err != nil {
		t.Fatalf("parsing rss: %v", err)
	}
	if feed.Title != "Example Crypto News" {
		t.Errorf("feed title = %q", feed.Title)
	}
	if len(feed.Entries) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(feed.Entries), feed.Entries)
	}

	first := feed.Entries[0]
	if first.Title != "Bitcoin surges to record high as ETF inflows soar" || first.URL != "https://example.test/btc-record" {
		t.Errorf("first entry = %+v", first)
	}
	if first.Summary != "Spot ETF demand & institutional buying lift the price." {
		t.Errorf("first summary = %q", first.Summary)
	}
	if want := time.Date(2026, 9, 2, 21, 24, 26, 0, time.UTC); !first.PublishedAt.Equal(want) {
		t.Errorf("first published = %v, want %v", first.PublishedAt, want)
	}

	second := feed.Entries[1]
	if second.Title != "‘Halted’: Exchange freezes withdrawals after hack" {
		t.Errorf("second title = %q", second.Title)
	}
	if second.URL != "https://example.test/exchange-hack" {
		t.Errorf("second url = %q, want the permalink guid", second.URL)
	}
	if second.Summary != "Users report frozen accounts." {
		t.Errorf("second summary = %q", second.Summary)
	}
	if want := time.Date(2026, 9, 2, 20, 0, 0, 0, time.UTC); !second.PublishedAt.Equal(want) {
		t.Errorf("second published = %v, want %v (dc:date)", second.PublishedAt, want)
	}

	third := feed.Entries[2]
	if third.URL != "https://example.test/undated?utm_source=rss" || !third.PublishedAt.IsZero() {
		t.Errorf("third entry = %+v", third)
	}
}

func TestParseAtom(t *testing.T) {
	feed, err := Parse(strings.NewReader(atomFixture))
	if err != nil {
		t.Fatalf("parsing atom: %v", err)
	}
	if feed.Title != "Example Atom Feed" || len(feed.Entries) != 2 {
		t.Fatalf("feed = %+v", feed)
	}

	first := feed.Entries[0]
	if first.Title != "Solana rallies on upgrade news" || first.URL != "https://example.test/sol-rally" {
		t.Errorf("first entry = %+v", first)
	}
	if first.Summary != "Validators upgrade smoothly." {
		t.Errorf("first summary = %q", first.Summary)
	}
	if want := time.Date(2026, 9, 2, 16, 30, 0, 0, time.UTC); !first.PublishedAt.Equal(want) {
		t.Errorf("first published = %v, want %v", first.PublishedAt, want)
	}

	second := feed.Entries[1]
	if second.URL != "https://example.test/lender-lawsuit" {
		t.Errorf("second url = %q, want the http id", second.URL)
	}
	if second.Summary != "The lawsuit alleges fraud." {
		t.Errorf("second summary = %q", second.Summary)
	}
	if want := time.Date(2026, 9, 1, 9, 15, 0, 0, time.UTC); !second.PublishedAt.Equal(want) {
		t.Errorf("second published = %v, want %v (updated)", second.PublishedAt, want)
	}
}

// TestParseRDF covers RSS 1.0: the items hang off the <rdf:RDF> root rather
// than the channel, and the date arrives as dc:date. The RBA publishes its
// media releases this way.
func TestParseRDF(t *testing.T) {
	doc := `<?xml version="1.0"?>
	<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	         xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/">
	  <channel rdf:about="https://www.rba.gov.au/">
	    <title>RBA Media Releases</title>
	    <link>https://www.rba.gov.au/</link>
	  </channel>
	  <item rdf:about="https://www.rba.gov.au/media-releases/2026/mr-26-01.html">
	    <title>Statement by the Governor: Monetary Policy Decision</title>
	    <link>https://www.rba.gov.au/media-releases/2026/mr-26-01.html</link>
	    <description>The Board decided to &lt;em&gt;hold&lt;/em&gt; the cash rate.</description>
	    <dc:date>2026-09-02T14:30:00+10:00</dc:date>
	  </item>
	  <item rdf:about="https://www.rba.gov.au/media-releases/2026/mr-26-02.html">
	    <title>Payments System Board Update</title>
	    <link>https://www.rba.gov.au/media-releases/2026/mr-26-02.html</link>
	    <dc:date>2026-09-01T09:00:00+10:00</dc:date>
	  </item>
	</rdf:RDF>`

	feed, err := Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatalf("parsing RDF feed: %v", err)
	}
	if feed.Title != "RBA Media Releases" {
		t.Errorf("feed title = %q", feed.Title)
	}
	if len(feed.Entries) != 2 {
		t.Fatalf("got %d entries, want 2: %+v", len(feed.Entries), feed.Entries)
	}
	first := feed.Entries[0]
	if first.Title != "Statement by the Governor: Monetary Policy Decision" ||
		first.URL != "https://www.rba.gov.au/media-releases/2026/mr-26-01.html" {
		t.Errorf("first entry = %+v", first)
	}
	if first.Summary != "The Board decided to hold the cash rate." {
		t.Errorf("first summary = %q", first.Summary)
	}
	if want := time.Date(2026, 9, 2, 4, 30, 0, 0, time.UTC); !first.PublishedAt.Equal(want) {
		t.Errorf("first published = %v, want %v", first.PublishedAt, want)
	}
	if feed.Entries[1].PublishedAt.IsZero() {
		t.Errorf("second entry lost its dc:date: %+v", feed.Entries[1])
	}
}

func TestParseRejectsOtherDocuments(t *testing.T) {
	for name, doc := range map[string]string{
		"html":  `<html><body>not a feed</body></html>`,
		"empty": ``,
		"junk":  `<<<`,
	} {
		if _, err := Parse(strings.NewReader(doc)); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
}

func TestParseLatin1(t *testing.T) {
	doc := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss version=\"2.0\"><channel><title>Caf\xe9</title>" +
		"<item><title>Caf\xe9 token</title><link>https://example.test/cafe</link></item></channel></rss>"
	feed, err := Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatalf("parsing latin-1: %v", err)
	}
	if feed.Title != "Café" || len(feed.Entries) != 1 || feed.Entries[0].Title != "Café token" {
		t.Fatalf("feed = %+v", feed)
	}
}

func TestParseTime(t *testing.T) {
	for in, want := range map[string]time.Time{
		"Wed, 02 Sep 2026 21:24:26 +0000": time.Date(2026, 9, 2, 21, 24, 26, 0, time.UTC),
		"Wed, 2 Sep 2026 21:24:26 GMT":    time.Date(2026, 9, 2, 21, 24, 26, 0, time.UTC),
		"2026-09-02T21:24:26-04:00":       time.Date(2026, 9, 3, 1, 24, 26, 0, time.UTC),
		"2026-09-02":                      time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC),
		"yesterday":                       {},
		"":                                {},
	} {
		if got := parseTime(in); !got.Equal(want) {
			t.Errorf("parseTime(%q) = %v, want %v", in, got, want)
		}
	}
}
