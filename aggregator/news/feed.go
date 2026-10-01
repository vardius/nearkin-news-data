// Feed fetching and parsing: RSS 2.0, RSS 1.0 (RDF) and
// Atom, the charsets feeds declare in practice, and markup reduced to one line of plain text.
package news

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	FetchTimeout = 15 * time.Second
	UserAgent    = "NearkinNews/0.1 (+https://vardius.github.io/nearkin-news/)"
	maxFeedBytes = 4 << 20
)

// Entry is one article as a feed lists it, before scoring. PublishedAt is
// zero when the feed gives no usable date.
type Entry struct {
	Title       string
	URL         string
	Summary     string
	PublishedAt time.Time
}

type Feed struct {
	Title   string
	Entries []Entry
}

// Fetch downloads and parses one feed within FetchTimeout.
func Fetch(ctx context.Context, client *http.Client, feedURL string) (Feed, error) {
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return Feed{}, fmt.Errorf("fetching feed %s: %w", feedURL, err)
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8, */*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		return Feed{}, fmt.Errorf("fetching feed %s: %w", feedURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Feed{}, fmt.Errorf("fetching feed %s: HTTP %d", feedURL, resp.StatusCode)
	}
	feed, err := Parse(io.LimitReader(resp.Body, maxFeedBytes))
	if err != nil {
		return Feed{}, fmt.Errorf("parsing feed %s: %w", feedURL, err)
	}
	return feed, nil
}

// Parse reads an RSS 2.0, RSS 1.0 (RDF) or Atom document.
func Parse(r io.Reader) (Feed, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Feed{}, err
	}
	root, err := rootElement(data)
	if err != nil {
		return Feed{}, err
	}
	switch root {
	case "rss":
		var doc rssDoc
		if err := decode(data, &doc); err != nil {
			return Feed{}, err
		}
		return doc.feed(), nil
	case "RDF":
		var doc rdfDoc
		if err := decode(data, &doc); err != nil {
			return Feed{}, err
		}
		return doc.feed(), nil
	case "feed":
		var doc atomDoc
		if err := decode(data, &doc); err != nil {
			return Feed{}, err
		}
		return doc.feed(), nil
	default:
		return Feed{}, fmt.Errorf("unsupported feed root element <%s>", root)
	}
}

func rootElement(data []byte) (string, error) {
	d := newDecoder(data)
	for {
		tok, err := d.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", errors.New("empty feed document")
			}
			return "", err
		}
		if start, ok := tok.(xml.StartElement); ok {
			return start.Name.Local, nil
		}
	}
}

func decode(data []byte, v any) error {
	return newDecoder(data).Decode(v)
}

func newDecoder(data []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = charsetReader
	return d
}

// charsetReader accepts the encodings feeds declare in practice: UTF-8 and
// ASCII pass through, Latin-1 family bytes map straight to runes.
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return input, nil
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1", "windows-1252", "cp1252":
		return latin1Reader{r: input}, nil
	}
	return nil, fmt.Errorf("unsupported feed charset %q", charset)
}

type latin1Reader struct {
	r io.Reader
}

// Read decodes half a buffer's worth of bytes: a Latin-1 byte is at most
// two bytes of UTF-8.
func (l latin1Reader) Read(p []byte) (int, error) {
	if len(p) < 2 {
		return 0, io.ErrShortBuffer
	}
	buf := make([]byte, len(p)/2)
	n, err := l.r.Read(buf)
	out := 0
	for _, b := range buf[:n] {
		out += utf8.EncodeRune(p[out:], rune(b))
	}
	return out, err
}

type rssDoc struct {
	Channel struct {
		Title string    `xml:"title"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

// Namespaced siblings (dc:description, media:title, atom:updated) share a
// local name with the plain elements, so each field collects every match
// and the first non-empty value wins.
type rssItem struct {
	Titles       []string `xml:"title"`
	Links        []string `xml:"link"`
	GUID         rssGUID  `xml:"guid"`
	Descriptions []string `xml:"description"`
	Encoded      []string `xml:"encoded"`
	PubDates     []string `xml:"pubDate"`
	Dates        []string `xml:"date"`
	Updated      []string `xml:"updated"`
}

type rssGUID struct {
	Value       string `xml:",chardata"`
	IsPermaLink string `xml:"isPermaLink,attr"`
}

func (d rssDoc) feed() Feed {
	f := Feed{Title: cleanText(d.Channel.Title), Entries: make([]Entry, 0, len(d.Channel.Items))}
	for _, it := range d.Channel.Items {
		link := firstNonEmpty(it.Links)
		if link == "" && it.GUID.IsPermaLink != "false" && isHTTP(it.GUID.Value) {
			link = strings.TrimSpace(it.GUID.Value)
		}
		f.Entries = append(f.Entries, Entry{
			Title:       cleanText(firstNonEmpty(it.Titles)),
			URL:         link,
			Summary:     cleanText(firstNonEmpty(append(it.Descriptions, it.Encoded...))),
			PublishedAt: parseTime(firstNonEmpty(append(append(it.PubDates, it.Dates...), it.Updated...))),
		})
	}
	return f
}

// rdfDoc is RSS 1.0: an <rdf:RDF> root whose <item> elements are its own
// children rather than the channel's, with the date in dc:date. DW publishes
// this way. The items carry the same element names as RSS 2.0, so they share
// rssItem and its first-non-empty rules.
type rdfDoc struct {
	Title string    `xml:"channel>title"`
	Items []rssItem `xml:"item"`
}

func (d rdfDoc) feed() Feed {
	var doc rssDoc
	doc.Channel.Title = d.Title
	doc.Channel.Items = d.Items
	return doc.feed()
}

type atomDoc struct {
	Title   string      `xml:"title"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title     string     `xml:"title"`
	Links     []atomLink `xml:"link"`
	ID        string     `xml:"id"`
	Summary   string     `xml:"summary"`
	Content   string     `xml:"content"`
	Published string     `xml:"published"`
	Updated   string     `xml:"updated"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
}

func (d atomDoc) feed() Feed {
	f := Feed{Title: cleanText(d.Title), Entries: make([]Entry, 0, len(d.Entries))}
	for _, e := range d.Entries {
		f.Entries = append(f.Entries, Entry{
			Title:       cleanText(e.Title),
			URL:         e.url(),
			Summary:     cleanText(firstNonEmpty([]string{e.Summary, e.Content})),
			PublishedAt: parseTime(firstNonEmpty([]string{e.Published, e.Updated})),
		})
	}
	return f
}

func (e atomEntry) url() string {
	for _, l := range e.Links {
		if (l.Rel == "" || l.Rel == "alternate") && strings.TrimSpace(l.Href) != "" {
			return strings.TrimSpace(l.Href)
		}
	}
	for _, l := range e.Links {
		if strings.TrimSpace(l.Href) != "" {
			return strings.TrimSpace(l.Href)
		}
	}
	if isHTTP(e.ID) {
		return strings.TrimSpace(e.ID)
	}
	return ""
}

func firstNonEmpty(values []string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func isHTTP(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

var timeLayouts = []string{
	time.RFC1123Z,
	time.RFC1123,
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	time.RFC822Z,
	time.RFC822,
	"2 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 MST",
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// cleanText turns feed markup into one line of plain text: tags dropped,
// entities decoded, whitespace collapsed.
func cleanText(s string) string {
	s = html.UnescapeString(stripTags(s))
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

func stripTags(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
			b.WriteByte(' ')
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}
