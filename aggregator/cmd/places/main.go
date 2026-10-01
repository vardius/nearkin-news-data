// Command places writes places.json: the cities a reader can pick as a place to follow, and
// the names the app shows for the phone's own position. It comes from the embedded gazetteer
// (GeoNames, CC BY 4.0) and changes only when the gazetteer does:
//
//	go run ./cmd/places -out places.json
//
// The app ships the list inside it, as public/data/places.json.
//
// Each row is [name, country, lat, lon, other names] for capitals and cities of 100,000 people or
// more, the biggest first, so a search shows the likely city first. Anywhere smaller can follow its
// nearest city, or the phone's location.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"

	"github.com/vardius/nearkin-news/aggregator/news"
)

func main() {
	out := flag.String("out", "places.json", "where to write the list")
	flag.Parse()
	data := news.DefaultGazetteerData()
	places := slices.Clone(data.Places)
	slices.SortStableFunc(places, func(a, b news.GazetteerPlace) int { return b.Pop - a.Pop })
	rows := [][]any{}
	for _, p := range places {
		if p.Pop < 100_000 && !p.Capital {
			continue
		}
		rows = append(rows, []any{p.Name, p.CC, p.Lat, p.Lon, searchNames(p)})
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, raw, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d places → %s (%d KB)\n", len(rows), *out, len(raw)/1024)
}

// searchNames are the other names a city goes by where people search in several languages; an
// empty list elsewhere, so every row has five fields.
func searchNames(p news.GazetteerPlace) []string {
	if p.Search == nil {
		return []string{}
	}
	return p.Search
}
