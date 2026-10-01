// Command aggregate fetches the catalogue's feeds and writes the file the app reads:
//
//	go run ./cmd/aggregate -out ../_site/news.json
//
// A feed that fails is reported and skipped; the run fails only when too few feeds answered, so
// one bad night does not publish an empty file over a good one.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vardius/nearkin-news/aggregator/news"
)

func main() {
	out := flag.String("out", "news.json", "where to write the file")
	window := flag.Duration("window", 48*time.Hour, "how far back to keep reports")
	max := flag.Int("max", 800, "the most reports to keep")
	minFeeds := flag.Float64("min-feeds", 0.6, "the share of feeds that must answer")
	previous := flag.String("previous", "https://vardius.github.io/nearkin-news-data/news.json",
		"the last published file, whose reports stand in for outlets that do not answer (a URL or a path; empty for none)")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	catalogue := news.DefaultCatalogue()
	client := &http.Client{Timeout: news.FetchTimeout}
	gaz := news.DefaultGazetteer()
	now := time.Now().UTC()

	var (
		mu       sync.Mutex
		items    []news.Item
		ok       int
		answered = map[string]bool{}
	)
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, spec := range catalogue {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			feed, err := news.Fetch(context.Background(), client, spec.URL)
			if err != nil {
				log.Warn("feed failed", "url", spec.URL, "error", err)
				return
			}
			built := make([]news.Item, 0, len(feed.Entries))
			for _, e := range feed.Entries {
				built = append(built, news.Build(e, spec, gaz, now))
			}
			mu.Lock()
			items = append(items, built...)
			ok++
			answered[spec.Name] = true
			mu.Unlock()
		})
	}
	wg.Wait()

	if float64(ok) < *minFeeds*float64(len(catalogue)) {
		log.Error("too few feeds answered; keeping the last file", "answered", ok, "of", len(catalogue))
		os.Exit(1)
	}

	silent := map[string]bool{}
	for _, spec := range catalogue {
		if !answered[spec.Name] {
			silent[spec.Name] = true
		}
	}
	if len(silent) > 0 && *previous != "" {
		if last, err := readPrevious(client, *previous); err != nil {
			log.Warn("no previous file to carry reports from", "from", *previous, "error", err)
		} else {
			carried := news.Carried(last, silent)
			items = append(items, carried...)
			log.Info("carried reports of silent outlets", "outlets", len(silent), "reports", len(carried))
		}
	}

	file := news.File{Version: news.FileVersion, Generated: now, Items: news.Merge(items, now.Add(-*window), *max)}
	seen := map[string]bool{}
	for _, spec := range catalogue {
		if !seen[spec.Name] {
			seen[spec.Name] = true
			file.Sources = append(file.Sources, news.Source{Name: spec.Name, URL: spec.URL, Lang: spec.Lang})
		}
	}
	data, err := json.Marshal(file)
	if err != nil {
		log.Error("encoding", "error", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		log.Error("writing", "error", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		log.Error("writing", "error", err)
		os.Exit(1)
	}
	fmt.Printf("%d feeds answered of %d; %d reports → %s (%d KB)\n", ok, len(catalogue), len(file.Items), *out, len(data)/1024)
}

// readPrevious reads the last published file, from a URL or a path.
func readPrevious(client *http.Client, from string) (news.File, error) {
	var data []byte
	if strings.HasPrefix(from, "http://") || strings.HasPrefix(from, "https://") {
		resp, err := client.Get(from)
		if err != nil {
			return news.File{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return news.File{}, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		if data, err = io.ReadAll(io.LimitReader(resp.Body, 16<<20)); err != nil {
			return news.File{}, err
		}
	} else {
		var err error
		if data, err = os.ReadFile(from); err != nil {
			return news.File{}, err
		}
	}
	var file news.File
	if err := json.Unmarshal(data, &file); err != nil {
		return news.File{}, err
	}
	if file.Version != news.FileVersion {
		return news.File{}, fmt.Errorf("file version %d, want %d", file.Version, news.FileVersion)
	}
	return file, nil
}
