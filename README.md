# Nearkin News data

The news collector behind [Nearkin News](https://vardius.github.io/nearkin-news/), the app that
answers *is it getting worse where we are?* Every hour it fetches public news feeds, reads each
headline for danger, places it on the map, and publishes one file:

**https://vardius.github.io/nearkin-news-data/news.json**

The app downloads that file and does the rest on the phone: the risk near a place, and the news in
order of how serious, how recent and how close it is. Nobody's location ever reaches this
repository or the file.

## What the file holds

The reports of the last 48 hours (at most 800), newest first. For each report: the headline, the
link to the original, the outlet, the language, the time, how dangerous it reads (0–100, and
whether it is urgent or hedged), what kind of danger (attack, fighting, casualties, infrastructure,
emergency measures, escalation, de-escalation, humanitarian), and the countries and places it
names, with coordinates. After the reports, the list of outlets it reads.

Headlines and links only, never article text. Every report opens on the site that published it.

## How it works

```
news feeds (RSS/Atom) ─► collector (Go, GitHub Actions, hourly) ─► news.json on GitHub Pages
                                                                       │
                  phone: downloads one file, ranks it for its places ◄─┘
```

- `aggregator/news/catalogue.go`: the feeds, in English, Ukrainian, Polish, Russian, Arabic and
  Hebrew. Each one answered from GitHub's runners when it was added; a feed that dies or turns the
  runners away is removed, not patched around.
- `aggregator/news/feed.go`: fetches and parses RSS 2.0, RSS 1.0 and Atom.
- `aggregator/news/lexicon.go`: the word lists that read a headline for danger, per language.
  Hedges ("reportedly", "unconfirmed") halve a reading; ceasefires and talks lower it.
- `aggregator/news/geo.go`: the gazetteer that turns place names into coordinates
  (`gazetteer.json.gz`, built from GeoNames).
- `aggregator/cmd/aggregate`: puts it together, drops duplicates across feeds, and writes the file.
  When an outlet does not answer for an hour, its reports are carried over from the last published
  file. When too few feeds answer, the run fails and the last file stays up; the app shows how old
  its news is.

`.github/workflows/collect.yml` runs it at seven minutes past every hour, and on every push.

## Run it

Needs Go (the version in `aggregator/go.mod`).

```bash
cd aggregator
go test ./...
go run ./cmd/aggregate -out news.json        # a fresh file, from the feeds, now
```

`-previous` is the file to carry silent outlets' reports from (the published one by default; a URL,
a path, or empty for none). `-window`, `-max` and `-min-feeds` set the 48 hours, the 800 reports
and the share of feeds that must answer.

To try a fresh file in the app, write it into the app's `public/data/news.json` and start the app
with `VITE_NEWS_URL=/data/news.json`.

The gazetteer and the app's city list change only when GeoNames is rebuilt:

```bash
cd aggregator                                             # with the GeoNames files, not committed
node ../scripts/country-names.mjs countryInfo.txt > country-names.json
go run ./cmd/gazetteer -cities cities15000.txt -countries countryInfo.txt \
  -names country-names.json -alternates alternatenames/
go run ./cmd/places -out places.json                      # the app's public/data/places.json
```

GitHub pauses the scheduled runs of a public repository after 60 days without activity. A push
keeps them going; once paused, "Enable workflow" in the Actions tab starts them again.

## Credits

- Places: [GeoNames](https://www.geonames.org/), CC BY 4.0.
- Headlines and links belong to their publishers.
