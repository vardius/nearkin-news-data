package news

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Each language added after English, Ukrainian and Polish is checked against real headlines from
// its feeds (testdata/headlines_<lang>.json): the danger ones must read as danger in the categories
// named, the calm ones must read as nothing, and the places ones must be placed.
type headlineCases struct {
	Danger []struct {
		Title       string     `json:"title"`
		Categories  []Category `json:"categories"`
		Urgent      bool       `json:"urgent"`
		MinSeverity int        `json:"minSeverity"`
	} `json:"danger"`
	Calm   []string `json:"calm"`
	Places []struct {
		Title string `json:"title"`
		Place string `json:"place"`
	} `json:"places"`
}

// feedHints are the countries the language's regional feeds cover, as the catalogue gives them.
var feedHints = map[string][]string{"he": {"IL", "PS", "LB"}}

func TestHeadlines(t *testing.T) {
	files, err := filepath.Glob("testdata/headlines_*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no headline tests: %v", err)
	}
	g := DefaultGazetteer()
	for _, f := range files {
		lang := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "headlines_"), ".json")
		t.Run(lang, func(t *testing.T) {
			lex := LexiconFor(lang)
			if lex == nil {
				t.Fatalf("no lexicon for %s", lang)
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var c headlineCases
			if err := json.Unmarshal(raw, &c); err != nil {
				t.Fatal(err)
			}
			for _, d := range c.Danger {
				r := lex.Read(d.Title)
				if r.Severity < d.MinSeverity {
					t.Errorf("reads %d, want at least %d: %s", r.Severity, d.MinSeverity, d.Title)
				}
				for _, cat := range d.Categories {
					if !slices.Contains(r.Categories, cat) {
						t.Errorf("not %s (%v): %s", cat, r.Categories, d.Title)
					}
				}
				if d.Urgent && !r.Urgent {
					t.Errorf("not urgent: %s", d.Title)
				}
			}
			for _, title := range c.Calm {
				if r := lex.Read(title); r.Severity != 0 {
					t.Errorf("calm headline reads %d (%v): %s", r.Severity, r.Categories, title)
				}
			}
			for _, p := range c.Places {
				_, places := g.Locate(p.Title, lang, feedHints[lang])
				if !slices.ContainsFunc(places, func(x Place) bool { return x.Name == p.Place }) {
					t.Errorf("not placed in %s (%v): %s", p.Place, places, p.Title)
				}
			}
		})
	}
}
