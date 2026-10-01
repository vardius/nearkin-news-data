// Package news turns public news feeds into the file Nearkin News reads: every report of the last
// two days with how dangerous it reads, what kind of danger, and where it happened.
package news

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Item is one report as the app receives it. Headlines and links only: never the article's text.
type Item struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	URL        string     `json:"url"`
	Source     string     `json:"source"`
	Lang       string     `json:"lang"`
	Published  time.Time  `json:"published"`
	Severity   int        `json:"severity"`
	Urgent     bool       `json:"urgent,omitempty"`
	Hedged     bool       `json:"hedged,omitempty"`
	Categories []Category `json:"categories,omitempty"`
	// Countries are every country the report names or happened in; Places are where it happened,
	// with coordinates, when the text says so clearly enough.
	Countries    []string `json:"countries,omitempty"`
	Places       []Place  `json:"places,omitempty"`
	Humanitarian bool     `json:"humanitarian,omitempty"`

	// titleKey spots the same story under two URLs.
	titleKey string
}

// Source is a feed as the app credits it.
type Source struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Lang string `json:"lang"`
}

// File is news.json, as published.
type File struct {
	Version   int       `json:"version"`
	Generated time.Time `json:"generated"`
	Sources   []Source  `json:"sources"`
	Items     []Item    `json:"items"`
}

const FileVersion = 1

var (
	// A Google-News-style " - Publisher" suffix, and everything that is not a letter or digit.
	titleSuffixRe = regexp.MustCompile(`\s+[-–|]\s+[^-–|]*$`)
	nonWordRe     = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	// Wire-service labels in front of a headline: "(LEAD)", "(URGENT)", "(2nd LD)".
	wireLabelRe = regexp.MustCompile(`^(\([^)]{1,25}\)\s*)+`)
)

// titleKey is the de-duplication key: the lowercased words of the title without a publisher suffix.
func titleKey(title string) string {
	t := titleSuffixRe.ReplaceAllString(title, "")
	return strings.Trim(nonWordRe.ReplaceAllString(strings.ToLower(t), " "), " ")
}

func itemID(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:8])
}

// datelineRe is a wire dateline, "SEOUL, Sept. 28 (Yonhap) --": where a report was filed, not
// where it happened.
var datelineRe = regexp.MustCompile(`^\s*[\p{Lu}][\p{Lu}\s.'’-]{2,}(,[^—–-]{0,40})?\s*(\([^)]{1,30}\))?\s*(--|—|–|-)\s*`)

// Build reads one feed entry: its danger in the feed's language, and its places.
func Build(e Entry, spec FeedSpec, g *Gazetteer, fetched time.Time) Item {
	e.Summary = datelineRe.ReplaceAllString(e.Summary, "")
	text := e.Title + ". " + e.Summary
	e.Title = wireLabelRe.ReplaceAllString(e.Title, "")
	it := Item{
		ID: itemID(e.URL), Title: e.Title, URL: e.URL, Source: spec.Name, Lang: spec.Lang,
		Published: e.PublishedAt, Humanitarian: spec.Humanitarian, titleKey: titleKey(e.Title),
	}
	if it.Published.IsZero() || it.Published.After(fetched) {
		it.Published = fetched
	}
	if lex := LexiconFor(spec.Lang); lex != nil {
		r := lex.ReadHeadline(e.Title, e.Summary)
		it.Severity, it.Urgent, it.Hedged, it.Categories = r.Severity, r.Urgent, r.Hedged, r.Categories
	}
	// Places from the headline; the summary only when the headline names none, and then only in
	// the countries the report or the feed is about, so a briefing's asides stay out.
	it.Countries, it.Places = g.Locate(e.Title, spec.Lang, spec.Countries)
	if len(it.Places) == 0 && e.Summary != "" {
		countries, places := g.Locate(text, spec.Lang, spec.Countries)
		about := unionStrings(it.Countries, spec.Countries)
		for _, p := range places {
			if p.CC == "" || slices.Contains(about, p.CC) || len(about) == 0 {
				it.Places = append(it.Places, p)
			}
		}
		it.Countries = unionStrings(it.Countries, countries)
	}
	return it
}

// Carried are the reports a previous file holds from the outlets in silent: those whose every feed
// failed this run. A newsroom that turns the runners away for an hour keeps its reports of the
// window instead of vanishing from the app until it answers again.
func Carried(previous File, silent map[string]bool) []Item {
	var out []Item
	for _, it := range previous.Items {
		if silent[it.Source] {
			it.titleKey = titleKey(it.Title)
			out = append(out, it)
		}
	}
	return out
}

// Merge keeps each story once, the earliest report of it, with the places the others found, and
// returns the stories of the window, newest first, at most max. When there are more, the stories
// that read as danger or name a place are kept first: the rest (sport, markets, culture) only fill
// the room that is left, so a busy general feed cannot push the war news out of the window.
func Merge(items []Item, since time.Time, max int) []Item {
	byKey := map[string]int{}
	var out []Item
	for _, it := range items {
		if it.Title == "" || it.URL == "" || it.Published.Before(since) {
			continue
		}
		i, ok := byKey[it.titleKey]
		if !ok {
			i, ok = similar(out, it)
		}
		if ok {
			kept := &out[i]
			if it.Published.Before(kept.Published) {
				it.Places, it.Countries = union(it.Places, kept.Places), unionStrings(it.Countries, kept.Countries)
				*kept = it
			} else {
				kept.Places, kept.Countries = union(kept.Places, it.Places), unionStrings(kept.Countries, it.Countries)
			}
			continue
		}
		byKey[it.titleKey] = len(out)
		out = append(out, it)
	}
	newest := func(a, b Item) int { return b.Published.Compare(a.Published) }
	slices.SortStableFunc(out, newest)
	if len(out) <= max {
		return out
	}
	kept := make([]Item, 0, max)
	for _, it := range out {
		if len(kept) < max && matters(it) {
			kept = append(kept, it)
		}
	}
	for _, it := range out {
		if len(kept) < max && !matters(it) {
			kept = append(kept, it)
		}
	}
	slices.SortStableFunc(kept, newest)
	return kept
}

// matters is whether a story reads as danger or says where something happened.
func matters(it Item) bool {
	return it.Severity > 0 || len(it.Places) > 0
}

// similar finds an earlier version of the same story from the same source: a wire service files a
// story again as it develops, with a few words changed. The newest wording wins in Merge's caller
// only by time order, which keeps the first report's time.
func similar(kept []Item, it Item) (int, bool) {
	words := wordSet(it.titleKey)
	for i, k := range kept {
		if k.Source != it.Source || absDuration(k.Published.Sub(it.Published)) > 24*time.Hour {
			continue
		}
		if jaccard(words, wordSet(k.titleKey)) >= 0.6 {
			return i, true
		}
	}
	return 0, false
}

func wordSet(key string) map[string]bool {
	set := map[string]bool{}
	for w := range strings.FieldsSeq(key) {
		set[w] = true
	}
	return set
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	common := 0
	for w := range a {
		if b[w] {
			common++
		}
	}
	return float64(common) / float64(len(a)+len(b)-common)
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func union(a, b []Place) []Place {
	out := slices.Clone(a)
	for _, p := range b {
		if !slices.ContainsFunc(out, func(q Place) bool { return q.Name == p.Name && q.CC == p.CC }) && len(out) < 5 {
			out = append(out, p)
		}
	}
	return out
}

func unionStrings(a, b []string) []string {
	out := slices.Clone(a)
	for _, s := range b {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
