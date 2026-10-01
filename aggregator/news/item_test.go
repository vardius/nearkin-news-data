package news

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

var at = time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)

func entry(title, url string, published time.Time) Entry {
	return Entry{Title: title, URL: url, PublishedAt: published}
}

func TestBuildReadsDangerAndPlace(t *testing.T) {
	spec := FeedSpec{Name: "Ukrinform", Lang: "en", Countries: []string{"UA"}}
	it := Build(entry("Russian airstrikes in Sumy leave two killed, five injured", "https://x.test/1", at.Add(-time.Hour)), spec, DefaultGazetteer(), at)
	if it.Severity < 55 || !it.Urgent || len(it.Places) != 1 || it.Places[0].Name != "Sumy" || it.Source != "Ukrinform" {
		t.Fatalf("got %+v", it)
	}
	future := Build(entry("Report", "https://x.test/2", at.Add(time.Hour)), spec, DefaultGazetteer(), at)
	if !future.Published.Equal(at) {
		t.Fatalf("a date in the future stays %v", future.Published)
	}
}

func TestBuildDropsWireLabelsAndDatelines(t *testing.T) {
	spec := FeedSpec{Name: "Yonhap", Lang: "en", Countries: []string{"KR", "KP"}}
	e := Entry{Title: "(LEAD) N. Korea fires ballistic missile into East Sea", URL: "https://x.test/3", PublishedAt: at,
		Summary: "SEOUL, Sept. 28 (Yonhap) -- North Korea fired a ballistic missile, the military said."}
	it := Build(e, spec, DefaultGazetteer(), at)
	if it.Title != "N. Korea fires ballistic missile into East Sea" {
		t.Fatalf("title %q", it.Title)
	}
	for _, p := range it.Places {
		if p.Name == "Seoul" {
			t.Fatalf("the dateline placed the report in Seoul: %+v", it.Places)
		}
	}
}

func TestMergeKeepsEachStoryOnce(t *testing.T) {
	items := []Item{
		{Title: "Gunmen kill 27 in two shootings", URL: "u1", Source: "BBC News", Published: at.Add(-2 * time.Hour), titleKey: titleKey("Gunmen kill 27 in two shootings")},
		{Title: "Gunmen kill 27 in two shootings - Reuters", URL: "u2", Source: "NPR", Published: at.Add(-time.Hour), titleKey: titleKey("Gunmen kill 27 in two shootings - Reuters"),
			Places: []Place{{Name: "Durban", CC: "ZA"}}},
		{Title: "S. Korean military conducts joint probe of DMZ blast site", URL: "u3", Source: "Yonhap", Published: at.Add(-3 * time.Hour),
			titleKey: titleKey("S. Korean military conducts joint probe of DMZ blast site")},
		{Title: "S. Korean military conducts joint survey on DMZ blast site", URL: "u4", Source: "Yonhap", Published: at.Add(-2 * time.Hour),
			titleKey: titleKey("S. Korean military conducts joint survey on DMZ blast site")},
		{Title: "Old story", URL: "u5", Source: "DW", Published: at.Add(-72 * time.Hour), titleKey: "old story"},
	}
	out := Merge(items, at.Add(-48*time.Hour), 100)
	if len(out) != 2 {
		t.Fatalf("got %d stories: %+v", len(out), out)
	}
	if out[0].URL != "u1" || len(out[0].Places) != 1 {
		t.Fatalf("the earliest report with every place found: %+v", out[0])
	}
	if out[1].URL != "u3" {
		t.Fatalf("the wire story's first version: %+v", out[1])
	}
}

func TestMergeKeepsDangerFirstWhenFull(t *testing.T) {
	var items []Item
	for i := range 6 {
		title := fmt.Sprintf("Market report %d", i)
		items = append(items, Item{Title: title, URL: title, Source: "DW", Published: at.Add(-time.Duration(i) * time.Minute), titleKey: titleKey(title)})
	}
	items = append(items,
		Item{Title: "Missile strike on Kharkiv", URL: "s1", Source: "BBC News", Severity: 60, Published: at.Add(-5 * time.Hour), titleKey: titleKey("Missile strike on Kharkiv")},
		Item{Title: "Talks in Geneva", URL: "s2", Source: "BBC News", Published: at.Add(-6 * time.Hour), titleKey: titleKey("Talks in Geneva"),
			Places: []Place{{Name: "Geneva", CC: "CH"}}},
	)
	out := Merge(items, at.Add(-48*time.Hour), 4)
	if len(out) != 4 {
		t.Fatalf("got %d stories, want 4", len(out))
	}
	urls := []string{}
	for _, it := range out {
		urls = append(urls, it.URL)
	}
	if !slices.Contains(urls, "s1") || !slices.Contains(urls, "s2") {
		t.Fatalf("the danger and the placed story must stay: %v", urls)
	}
	for i := 1; i < len(out); i++ {
		if out[i].Published.After(out[i-1].Published) {
			t.Fatalf("not newest first: %v", urls)
		}
	}
}

func TestCarriedKeepsOnlySilentOutlets(t *testing.T) {
	previous := File{Version: FileVersion, Items: []Item{
		{Title: "Missile strike on Odesa", URL: "a1", Source: "Ukrinform", Published: at.Add(-3 * time.Hour)},
		{Title: "Talks resume in Geneva", URL: "b1", Source: "BBC News", Published: at.Add(-2 * time.Hour)},
	}}
	carried := Carried(previous, map[string]bool{"Ukrinform": true})
	if len(carried) != 1 || carried[0].URL != "a1" {
		t.Fatalf("carried %+v, want the silent outlet's report only", carried)
	}
	// A carried report is the same story as a fresh one with its title.
	fresh := Item{Title: "Missile strike on Odesa", URL: "a2", Source: "Ukrinform", Published: at.Add(-3 * time.Hour), titleKey: titleKey("Missile strike on Odesa")}
	if out := Merge(append(carried, fresh), at.Add(-48*time.Hour), 10); len(out) != 1 {
		t.Fatalf("merged %d stories, want 1", len(out))
	}
}
