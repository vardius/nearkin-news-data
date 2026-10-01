// Command gazetteer builds news/gazetteer.json.gz, the places the aggregator can recognise, from
// GeoNames (geonames.org, CC BY 4.0) and the country names of scripts/country-names.mjs:
//
//	go run ./cmd/gazetteer -cities cities15000.txt -countries countryInfo.txt \
//	  -names country-names.json -words /usr/share/dict/words -alternates alternatenames/
//
// Cities with at least 15,000 people count in the countries at war or near one, and from 100,000
// elsewhere. A single-word city name that is also an everyday English word ("Mobile", "Nice") is
// marked ambiguous, and the aggregator then wants more context before it believes it. Parts of a
// city (GeoNames PPLX, such as the Kyivskyi district of Kharkiv) are left out: the news names the
// city, and a district's name is often an everyday adjective.
//
// The alternates folder holds GeoNames' per-country name lists (alternatenames/UA.zip and the
// like, unzipped): they say which language each name is in, which the city list's search needs.
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/vardius/nearkin-news/aggregator/news"
)

// focus are the countries where smaller towns matter: at war, next to one, or preparing for one.
var focus = strings.Fields(`UA RU BY MD PL LT LV EE FI SE NO GE AM AZ TR IL PS LB SY IQ IR JO YE SA SD SS ET ER SO KE
	CD CF ML BF NE NG TD CM MZ LY EG AF PK IN MM BD TH KH TW KR KP PH VN RS XK BA RO HT VE CO EC MX`)

func main() {
	citiesPath := flag.String("cities", "cities15000.txt", "GeoNames cities15000.txt")
	countriesPath := flag.String("countries", "countryInfo.txt", "GeoNames countryInfo.txt")
	namesPath := flag.String("names", "country-names.json", "country names from scripts/country-names.mjs")
	wordsPath := flag.String("words", "/usr/share/dict/words", "an English word list, one word per line")
	alternatesPath := flag.String("alternates", "", "a folder of GeoNames per-country alternate names (UA.txt…)")
	out := flag.String("out", "news/gazetteer.json.gz", "where to write the gazetteer")
	flag.Parse()

	words := readWords(*wordsPath)
	var g news.GazetteerData

	var names map[string][]string
	raw, err := os.ReadFile(*namesPath)
	check(err)
	check(json.Unmarshal(raw, &names))

	capitals := map[string]bool{}
	byID := map[string]int{}
	for _, line := range readTSV(*countriesPath) {
		if len(line) < 6 {
			continue
		}
		cc, capital := line[0], line[5]
		capitals[cc+"/"+capital] = true
		g.Countries = append(g.Countries, news.GazetteerCountry{CC: cc, Names: withEnglish(line[4], names[cc])})
	}

	for _, f := range readTSV(*citiesPath) {
		if len(f) < 15 {
			continue
		}
		id, name, ascii, alternates, cc, feature := f[0], f[1], f[2], f[3], f[8], f[7]
		if feature == "PPLX" {
			continue
		}
		pop, _ := strconv.Atoi(f[14])
		lat, _ := strconv.ParseFloat(f[4], 64)
		lon, _ := strconv.ParseFloat(f[5], 64)
		if pop < 100_000 && !slices.Contains(focus, cc) {
			continue
		}
		place := news.GazetteerPlace{
			Name: name, CC: cc, Lat: round(lat), Lon: round(lon), Pop: pop,
			Capital: feature == "PPLC" || capitals[cc+"/"+name],
		}
		place.Alt = alternateNames(name, ascii, alternates)
		place.Ambiguous = !strings.Contains(name, " ") && words[strings.ToLower(name)]
		if place.Pop >= 100_000 || place.Capital {
			byID[id] = len(g.Places)
		}
		g.Places = append(g.Places, place)
	}
	if *alternatesPath != "" {
		addSearchNames(g.Places, byID, *alternatesPath)
	}
	for i := range g.Places {
		key := g.Places[i].CC + "/" + g.Places[i].Name
		g.Places[i].Alt = append(g.Places[i].Alt, declined(oblasts[key])...)
		g.Places[i].Alt = append(g.Places[i].Alt, moreNames[key]...)
	}
	for _, r := range regions {
		r.Alt = declined(r.Alt)
		g.Regions = append(g.Regions, r)
	}

	file, err := os.Create(*out)
	check(err)
	zw, err := gzip.NewWriterLevel(file, gzip.BestCompression)
	check(err)
	check(json.NewEncoder(zw).Encode(g))
	check(zw.Close())
	check(file.Close())
	fmt.Printf("%d countries, %d places, %d regions → %s\n", len(g.Countries), len(g.Places), len(g.Regions), *out)
}

// regions are places GeoNames has no city for but the news names every day. They carry no country:
// coordinates are what proximity needs, and the gazetteer takes no side on who a region belongs to.
var regions = []news.GazetteerPlace{
	{Name: "Crimea", Lat: 44.95, Lon: 34.1, Alt: []string{"Krym", "Крим", "Крым", "Kırım", "Crimée", "Krim", "חצי האי קרים", "القرم", "شبه جزيرة القرم"}},
	{Name: "Donbas", Lat: 48.0, Lon: 37.8, Alt: []string{"Donbass", "Донбас", "Донбасс", "Donbasie", "דונבאס", "דונבס", "دونباس", "الدونباس", "حوض دونباس"}},
	{Name: "West Bank", Lat: 31.95, Lon: 35.25, Alt: []string{"Zachodni Brzeg", "Західний берег", "Западный берег", "Cisjordanie", "Westjordanland", "Западного берега", "Западном берегу", "גדה המערבית", "גדה", "יהודה ושומרון", "שומרון", "יו\"ש", "איו\"ש", "الضفة الغربية", "الضفة"}},
	// "Gaza" alone is the Strip far more often than the city: it is found with no country named.
	{Name: "Gaza Strip", Lat: 31.42, Lon: 34.36, Alt: []string{"Gaza", "Strefa Gazy", "Сектор Газа", "Газа", "Gazastreifen", "Bande de Gaza", "غزة", "قطاع غزة", "עזה", "רצועת עזה", "Сектора Газа", "Секторе Газа", "Газы"}},
	{Name: "Golan Heights", Lat: 33.0, Lon: 35.75, Alt: []string{"Golan", "Голанские высоты", "Голанских высот", "Голанских высотах", "Голаны", "רמת הגולן", "הגולן", "الجولان", "هضبة الجولان", "مرتفعات الجولان"}},
	{Name: "Kashmir", Lat: 34.1, Lon: 74.8, Alt: []string{"Kaszmir", "Кашмір", "Кашмир", "קשמיר", "كشمير"}},
	{Name: "Darfur", Lat: 13.5, Lon: 24.0, Alt: []string{"Дарфур", "דארפור", "דרפור", "دارفور"}},
	{Name: "Tigray", Lat: 14.0, Lon: 38.5, Alt: []string{"Tigraj", "Тиграй", "Тыграй", "Тыграе", "טיגראי", "תיגראי", "تيغراي", "تيجراي"}},
	{Name: "Rakhine", Lat: 20.1, Lon: 93.0, Alt: []string{"Arakan", "Rakhine State", "Ракхайн", "Аракан", "ראקין", "רקהיין", "ארקאן", "راخين", "أراكان"}},
	{Name: "Nagorno-Karabakh", Lat: 39.8, Lon: 46.75, Alt: []string{"Karabakh", "Karabach", "Карабах", "Górski Karabach", "Нагорный Карабах", "נגורנו-קרבאך", "קרבאך", "ناغورنو كاراباخ", "ناغورني كاراباخ", "ناغورني قره باغ", "قره باغ", "كاراباخ"}},
	{Name: "Transnistria", Lat: 47.2, Lon: 29.4, Alt: []string{"Naddniestrze", "Придністров'я", "Приднестровье", "ПМР", "טרנסניסטריה", "טרנסדנייסטר", "ترانسنيستريا", "ترانسنستريا"}},
	{Name: "Sinai", Lat: 29.5, Lon: 33.8, Alt: []string{"Synaj", "Синай", "Синае", "Синайский полуостров", "חצי האי סיני", "בסיני", "לסיני", "سيناء", "شبه جزيرة سيناء"}},
	{Name: "Kursk region", Lat: 51.7, Lon: 36.2, Alt: []string{"Kursk oblast", "Курщина", "Курська область", "Курская область", "obwód kurski", "Курской области", "Курскую область", "מחוז קורסק", "مقاطعة كورسك", "منطقة كورسك", "إقليم كورسك"}},
	{Name: "Korean Demilitarized Zone", Lat: 38.0, Lon: 127.0, Alt: []string{"DMZ", "Demilitarized Zone", "Demilitarised Zone", "Корейская демилитаризованная зона", "Корейской демилитаризованной зоне", "ДМЗ", "المنطقة منزوعة السلاح بين الكوريتين", "المنطقة المنزوعة السلاح بين الكوريتين"}},
}

// oblasts are the names the news gives Ukraine's oblasts and Russia's border regions, keyed by
// their capital: a report "на Харківщині" or "в Харьковской области" is placed at Kharkiv, as
// "Kharkiv Oblast" always was. The colloquial name is the one Ukrainian headlines use, and takes the
// case endings the city names do; the formal names are declined by declined.
var oblasts = map[string][]string{
	"UA/Kyiv":         {"Kyiv Oblast", "Kyiv region", "Київщина", "Київська область", "Киевщина", "Киевская область"},
	"UA/Kharkiv":      {"Kharkiv region", "Харківщина", "Харківська область", "Харьковщина", "Харьковская область"},
	"UA/Sumy":         {"Sumy Oblast", "Sumy region", "Сумщина", "Сумська область", "Сумская область"},
	"UA/Chernihiv":    {"Chernihiv Oblast", "Chernihiv region", "Чернігівщина", "Чернігівська область", "Черниговская область"},
	"UA/Donetsk":      {"Donetsk Oblast", "Donetsk region", "Донеччина", "Донецька область", "Донецкая область"},
	"UA/Luhansk":      {"Luhansk Oblast", "Luhansk region", "Луганщина", "Луганська область", "Луганская область"},
	"UA/Zaporizhzhya": {"Zaporizhzhia Oblast", "Zaporizhzhia region", "Запорізька область", "Запорожская область"},
	"UA/Kherson":      {"Kherson Oblast", "Kherson region", "Херсонщина", "Херсонська область", "Херсонская область"},
	"UA/Dnipro":       {"Dnipropetrovsk Oblast", "Dnipropetrovsk region", "Дніпропетровщина", "Дніпропетровська область", "Днепропетровская область"},
	"UA/Mykolayiv":    {"Mykolaiv Oblast", "Mykolaiv region", "Миколаївщина", "Миколаївська область", "Николаевская область"},
	"UA/Odesa":        {"Odesa Oblast", "Odesa region", "Odessa region", "Одещина", "Одеська область", "Одесская область"},
	"UA/Poltava":      {"Poltava Oblast", "Poltava region", "Полтавщина", "Полтавська область", "Полтавская область"},
	"RU/Belgorod":     {"Belgorod Oblast", "Belgorod region", "Бєлгородщина", "Бєлгородська область", "Белгородская область"},
	"RU/Bryansk":      {"Bryansk Oblast", "Bryansk region", "Брянщина", "Брянська область", "Брянская область"},
}

// moreNames are names the press uses that GeoNames lacks, keyed by the place they mean.
var moreNames = map[string][]string{
	"UA/Kharkiv":           {"خاركيف"},
	"UA/Zaporizhzhya":      {"زابوريجيا"},
	"UA/Pokrovsk":          {"بوكروفسك"},
	"UA/Bakhmut":           {"باخموت"},
	"LB/Nabatîyé et Tahta": {"Nabatieh", "النبطية", "נבטייה"},
	"LB/Beirut":            {"الضاحية الجنوبية", "דאחייה"},
	"LB/Baalbek":           {"בעלבק"},
	"SD/Kosti":             {"كوستي", "النيل الأبيض"},
	"SD/Dilling":           {"الدلنج"},
	"KR/Seoul":             {"سول"},
	"IL/Ashkelon":          {"عسقلان"},
	"IL/Sderot":            {"سديروت"},
	"PS/Khān Yūnis":        {"Khan Younis", "חאן יונס"},
	"PS/Dayr al Balaḩ":     {"Deir al-Balah", "דיר אל-בלח"},
	"PS/Bayt Lāhyā":        {"Beit Lahia", "בית להיא"},
	"PS/Ţūlkarm":           {"טולכרם"},
}

var (
	ukOblast = regexp.MustCompile(`^(\S+)ька область$`)
	ruOblast = regexp.MustCompile(`^(\S+)кая область$`)
)

// declined is a name with the case forms of an "…ська область" or "…ская область": headlines write
// "в Харківській області", "в Белгородской области". (Polish "w obwodzie charkowskim" is not found:
// names in Latin script are looked for by their capital letter.)
func declined(names []string) []string {
	var out []string
	for _, n := range names {
		out = append(out, n)
		if m := ukOblast.FindStringSubmatch(n); m != nil {
			out = append(out, m[1]+"ької області", m[1]+"ькій області", m[1]+"ьку область", m[1]+"ькою областю")
		} else if m := ruOblast.FindStringSubmatch(n); m != nil {
			out = append(out, m[1]+"кой области", m[1]+"кую область", m[1]+"кой областью")
		}
	}
	return out
}

// searchLanguages are the languages whose names the city list offers: those of the app and the
// news, Russian and Belarusian, which many readers in Ukraine and around it type, and the national
// languages of the countries with alternate lists.
var searchLanguages = map[string]bool{"en": true, "uk": true, "pl": true, "ru": true, "be": true, "lt": true, "lv": true, "et": true, "ka": true, "kk": true, "ro": true}

// addSearchNames gives the big cities of the countries in dir their names in searchLanguages,
// historic ones included (Kiev), colloquial ones not.
func addSearchNames(places []news.GazetteerPlace, byID map[string]int, dir string) {
	files, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	check(err)
	for _, file := range files {
		for _, f := range readTSV(file) {
			if len(f) < 8 || !searchLanguages[f[2]] || f[6] == "1" {
				continue
			}
			i, ok := byID[f[1]]
			if !ok {
				continue
			}
			name := strings.TrimSpace(f[3])
			if name == "" || len([]rune(name)) > 40 || strings.ContainsAny(name, "()0123456789") {
				continue
			}
			p := &places[i]
			if strings.EqualFold(name, p.Name) || slices.ContainsFunc(p.Search, func(n string) bool { return strings.EqualFold(n, name) }) {
				continue
			}
			p.Search = append(p.Search, name)
		}
	}
}

// alternateNames keeps the other names a city goes by in Latin, Cyrillic, Arabic and Hebrew
// script, without airport codes and without duplicates of the main name.
func alternateNames(name, ascii, list string) []string {
	seen := map[string]bool{strings.ToLower(name): true}
	var out []string
	add := func(n string) {
		n = strings.TrimSpace(n)
		key := strings.ToLower(n)
		if n == "" || seen[key] || len([]rune(n)) < 3 || len([]rune(n)) > 40 || !wanted(n) {
			return
		}
		seen[key] = true
		out = append(out, n)
	}
	add(ascii)
	for n := range strings.SplitSeq(list, ",") {
		add(n)
	}
	return out
}

func wanted(n string) bool {
	if isCode(n) {
		return false
	}
	for _, r := range n {
		switch {
		case r == ' ' || r == '-' || r == '\'' || r == '’' || r == '.':
		case unicode.In(r, unicode.Latin, unicode.Cyrillic, unicode.Arabic, unicode.Hebrew):
		case unicode.Is(unicode.Mn, r):
		default:
			return false
		}
	}
	return true
}

// isCode spots IATA and similar codes: short and all capitals.
func isCode(n string) bool {
	if len([]rune(n)) > 4 {
		return false
	}
	for _, r := range n {
		if !unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

func withEnglish(english string, others []string) []string {
	out := []string{english}
	for _, n := range others {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func readWords(path string) map[string]bool {
	words := map[string]bool{}
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		w := s.Text()
		// Only everyday words: a capitalised entry is itself a name.
		if w != "" && unicode.IsLower([]rune(w)[0]) {
			words[w] = true
		}
	}
	return words
}

func readTSV(path string) [][]string {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	var rows [][]string
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 1<<20), 1<<24)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	check(s.Err())
	return rows
}

func round(v float64) float64 {
	return float64(int(v*1000+0.5*sign(v))) / 1000
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
