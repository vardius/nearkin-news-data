package news

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// The gazetteer is built by cmd/gazetteer from GeoNames (geonames.org, CC BY 4.0).
//
//go:embed gazetteer.json.gz
var gazetteerGz []byte

// GazetteerData is the gazetteer as cmd/gazetteer writes it.
type GazetteerData struct {
	Countries []GazetteerCountry `json:"countries"`
	Places    []GazetteerPlace   `json:"places"`
	Regions   []GazetteerPlace   `json:"regions"`
}

// GazetteerCountry is a country and its names in the languages the news comes in.
type GazetteerCountry struct {
	CC    string   `json:"cc"`
	Names []string `json:"names"`
}

// GazetteerPlace is a city or a region.
type GazetteerPlace struct {
	Name      string   `json:"n"`
	CC        string   `json:"cc,omitempty"`
	Lat       float64  `json:"lat"`
	Lon       float64  `json:"lon"`
	Pop       int      `json:"pop,omitempty"`
	Capital   bool     `json:"cap,omitempty"`
	Ambiguous bool     `json:"amb,omitempty"`
	Alt       []string `json:"alt,omitempty"`
	// Search are the names a reader may type for a big city where people search in several
	// languages (Київ, Kijów, Kiev for Kyiv): only the city list of the app uses them.
	Search []string `json:"s,omitempty"`
}

// Place is where a report happened, as the app receives it.
type Place struct {
	Name string  `json:"name"`
	CC   string  `json:"cc,omitempty"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	// Kind is "city" or "region".
	Kind string `json:"kind"`
}

// countryAliases are the short forms headlines use that the locale data does not list. Aliases of
// three letters or fewer count only when written in capitals ("US", not "us").
var countryAliases = map[string][]string{
	"US": {"US", "U.S.", "USA", "U.S.A.", "США", "Соединённые Штаты", "ארה\"ב", "أمريكا", "أميركا"},
	"GB": {"UK", "U.K.", "Britain", "Британия", "Англия", "אנגליה", "ממלכה המאוחדת", "بريطانيا"},
	"CD": {"DRC", "DR Congo", "ДРК", "ДР Конго", "Демократическая Республика Конго", "קונגו", "الكونغو الديمقراطية", "جمهورية الكونغو الديمقراطية"},
	"PS": {"Palestine", "Палестина", "Палестины", "פלסטין", "רשות הפלסטינית", "فلسطين"},
	"MM": {"Burma", "Мьянма", "Бирма", "Мьянмы", "מיאנמר", "בורמה", "ميانمار", "بورما"},
	"TR": {"Turkey", "Türkiye", "תורכיה"},
	"CZ": {"Czech Republic", "צ'כיה"},
	"CI": {"Ivory Coast", "كوت ديفوار"},
	"KP": {"North Korea", "Северная Корея", "Северной Кореи", "Северной Корее", "Северную Корею", "צפון קוריאה"},
	"KR": {"South Korea", "Южная Корея", "Южной Кореи", "Южной Корее", "Южную Корею", "דרום קוריאה"},
	"RU": {"РФ", "Российская Федерация"},
	"UA": {"Украины"},
	"DE": {"ФРГ"},
	"CN": {"КНР", "Китая"},
	"IL": {"Израиля"},
	"SA": {"Саудовской Аравии", "סעודיה", "السعودية"},
	"ZA": {"ЮАР"},
	"BY": {"Белоруссия", "Беларуси", "בלרוס", "بيلاروسيا", "روسيا البيضاء"},
	"MD": {"Молдавия", "Молдовы", "مولدافيا"},
	"LT": {"Литвы"},
	"VE": {"Венесуэлы"},
	"KG": {"Кыргызстан", "قرغيزستان"},
	"AE": {"אמירויות", "איחוד האמירויות", "الإمارات"},
	"CF": {"רפובליקה המרכז-אפריקאית", "أفريقيا الوسطى"},
	"IQ": {"עירק"},
	"SE": {"שבדיה"},
	"NO": {"נורבגיה"},
	"TW": {"טאיוואן"},
	"PH": {"פיליפינים"},
	"BA": {"בוסניה", "البوسنة"},
	"ER": {"אריתראה"},
	"AZ": {"אזרבייג'ן"},
	"DZ": {"אלג'יריה"},
	"TD": {"צ'אד"},
	"NE": {"ניז'ר"},
	"CL": {"צ'ילה"},
	"OM": {"سلطنة عمان"},
	"ML": {"جمهورية مالي"},
	"MK": {"مقدونيا"},
	"HU": {"المجر"},
	"DK": {"الدنمارك"},
	"BD": {"بنجلاديش"},
}

// demonyms name a country without saying anything happened there ("Russian drones hit Kyiv"):
// they help decide which Kyiv, but the report is not tagged with that country. Stems, as in the
// lexicon.
var demonyms = map[string]string{
	"israeli": "IL", "palestinian": "PS", "russian": "RU", "ukrainian": "UA", "syrian": "SY", "lebanese": "LB",
	"iranian": "IR", "iraqi": "IQ", "yemeni": "YE", "saudi": "SA", "sudanese": "SD", "afghan": "AF", "pakistani": "PK",
	"indian": "IN", "burmese": "MM", "myanmar": "MM", "taiwanese": "TW", "chinese": "CN", "polish": "PL",
	"lithuanian": "LT", "latvian": "LV", "estonian": "EE", "georgian": "GE", "armenian": "AM", "azerbaijani": "AZ",
	"turkish": "TR", "belarusian": "BY", "moldovan": "MD", "egyptian": "EG", "libyan": "LY", "ethiopian": "ET",
	"somali": "SO", "congolese": "CD", "malian": "ML", "nigerian": "NG", "haitian": "HT", "venezuelan": "VE",
	"colombian": "CO", "mexican": "MX", "finnish": "FI", "swedish": "SE", "houthi": "YE", "kurdish": "IQ",
	"російськ": "RU", "росіян": "RU", "українськ": "UA", "ізраїльськ": "IL", "палестинськ": "PS", "іранськ": "IR",
	"білоруськ": "BY", "польськ": "PL", "rosyjsk": "RU", "rosjan": "RU", "ukraińsk": "UA", "izraelsk": "IL",
	"palestyńsk": "PS", "irańsk": "IR", "białorusk": "BY", "polsk": "PL",
	"российск": "RU", "россиян": "RU", "русск": "RU", "украинск": "UA", "украинц": "UA", "израильск": "IL", "израильтян": "IL", "палестинск": "PS", "палестинц": "PS", "сирийск": "SY", "сирийц": "SY", "ливанск": "LB", "ливанц": "LB", "иранск": "IR", "иранц": "IR", "иракск": "IQ", "иракц": "IQ", "курд": "IQ", "йеменск": "YE", "йеменц": "YE", "хусит": "YE", "саудовск": "SA", "суданск": "SD", "суданц": "SD", "афганск": "AF", "афганц": "AF", "пакистанск": "PK", "пакистанц": "PK", "индийск": "IN", "индийц": "IN", "мьянманск": "MM", "бирманск": "MM", "тайваньск": "TW", "тайванц": "TW", "китайск": "CN", "китайц": "CN", "польск": "PL", "литовск": "LT", "литовц": "LT", "латвийск": "LV", "латыш": "LV", "эстонск": "EE", "эстонц": "EE", "грузин": "GE", "армян": "AM", "азербайджанск": "AZ", "азербайджанц": "AZ", "турецк": "TR", "белорус": "BY", "молдав": "MD", "египетск": "EG", "египтян": "EG", "ливийск": "LY", "ливийц": "LY", "эфиоп": "ET", "сомалийск": "SO", "сомалийц": "SO", "конголез": "CD", "малийск": "ML", "малийц": "ML", "нигерийск": "NG", "нигерийц": "NG", "гаитян": "HT", "венесуэльск": "VE", "венесуэльц": "VE", "колумбийск": "CO", "колумбийц": "CO", "мексикан": "MX", "финск": "FI", "финн": "FI", "швед": "SE",
	"ישראלי": "IL", "פלסטיני": "PS", "עזתי": "PS", "רוסי": "RU", "אוקראיני": "UA", "סורי": "SY", "לבנוני": "LB", "איראני": "IR", "עיראקי": "IQ", "עירקי": "IQ", "תימני": "YE", "חות'": "YE", "חותי": "YE", "סעודי": "SA", "סודני": "SD", "אפגני": "AF", "פקיסטני": "PK", "הודית": "IN", "הודים": "IN", "בורמזי": "MM", "טייוואני": "TW", "טאיוואני": "TW", "סיני": "CN", "פולני": "PL", "לטבי": "LV", "אסטוני": "EE", "גאורגי": "GE", "ארמני": "AM", "אזרבייג": "AZ", "אזרי": "AZ", "טורקי": "TR", "תורכי": "TR", "בלארוסי": "BY", "בלרוסי": "BY", "מולדובני": "MD", "מצרי": "EG", "אתיופי": "ET", "סומלי": "SO", "קונגולזי": "CD", "ניגרי": "NG", "ונצואלי": "VE", "קולומביאני": "CO", "מקסיקני": "MX", "פינלנדי": "FI", "שוודי": "SE", "שבדי": "SE", "כורדי": "IQ",
	"إسرائيلي": "IL", "فلسطيني": "PS", "روسي": "RU", "أوكراني": "UA", "سوري": "SY", "لبناني": "LB", "إيراني": "IR", "عراقي": "IQ", "يمني": "YE", "سعودي": "SA", "سوداني": "SD", "أفغان": "AF", "باكستاني": "PK", "هندي": "IN", "بورمي": "MM", "ميانماري": "MM", "تايواني": "TW", "صيني": "CN", "بولندي": "PL", "ليتواني": "LT", "لاتفي": "LV", "إستوني": "EE", "جورجي": "GE", "أرمن": "AM", "أذربيجاني": "AZ", "أذري": "AZ", "تركي": "TR", "أتراك": "TR", "بيلاروسي": "BY", "مولدوفي": "MD", "مصري": "EG", "ليبي": "LY", "إثيوبي": "ET", "صومالي": "SO", "كونغولي": "CD", "نيجيري": "NG", "هايتي": "HT", "فنزويلي": "VE", "كولومبي": "CO", "مكسيكي": "MX", "فنلندي": "FI", "سويدي": "SE", "حوثي": "YE", "كردي": "IQ", "أكراد": "IQ", "احتلال": "PS", "مستوطن": "PS",
}

// firstNames are given names and surnames that stems would otherwise read as towns ("Сергій" as
// Серго, the old Kadiyivka; "Медведев" as Medvedevo).
var firstNames = map[string]bool{
	"сергій": true, "олександр": true, "андрій": true, "юрій": true, "віталій": true, "дмитро": true, "олег": true,
	"ігор": true, "михайло": true, "віктор": true, "петро": true, "павло": true, "іван": true, "микола": true,
	"василь": true, "богдан": true, "роман": true, "максим": true, "денис": true, "олена": true, "юлія": true,
	"ірина": true, "тетяна": true, "наталія": true, "ольга": true, "сергей": true, "александр": true, "владимир": true,
	"дмитрий": true, "михаил": true, "sergiusz": true, "aleksander": true, "andrzej": true, "piotr": true, "paweł": true,
	"анна": true, "артем": true, "артём": true, "ярослав": true, "марк": true,
	"медведев": true, "иванов": true, "павлов": true, "королев": true, "калинин": true, "романов": true, "белов": true, "назаров": true,
	"אריאל": true, "אלעד": true, "עדן": true, "רני": true, "רעות": true, "מוריה": true, "ציון": true, "סופיה": true, "אליזבת": true, "קרן": true, "ברק": true, "מוחמד": true,
}

// notPlaces are city names that are far more often something else in the news.
var notPlaces = map[string]bool{
	"duma": true, "kremlin": true, "hamas": true, "hezbollah": true, "white house": true,
	// Volodymyr-Volynskyi is also "Volodymyr" since 2021: in the news that is nearly always Zelensky.
	"volodymyr": true, "володимир": true, "włodzimierz": true,
	// Hebrew: everyday words that are also names of places.
	"הודו": true, "פרו": true, // "they admitted" and "pro-" before India and Peru
	"שלם": true, "שָׁלֵם": true, "ציון": true, "צִיּוֹן": true, "מוריה": true, "מוֹרִיָּה": true, "הַקֹּדֶשׁ": true, "מודיעין": true, "רעות": true, "רחובות": true, "שהם": true, "חורה": true, "נשר": true, "אלעד": true, "אריאל": true, "חפה": true, "גבל": true, "בשרי": true, "קום": true, "פונה": true, "מכה": true, "בורסה": true, "אגרה": true, "בלם": true, "קנו": true, "סלטה": true, "מסרו": true, "מאלה": true, "דוחה": true, "בצרה": true, "עדן": true, "אופה": true, "ברמן": true, "וגדה": true, "קירוב": true, "פניקס": true, "פרת'": true, "לימה": true, "וין": true, "ואן": true, "דקר": true, "אבה": true, "איב": true, "סופיה": true, "אל מדינה": true, "אל עין": true, "מקנס": true, "דפוק": true, "חמה": true, "קרן": true, "ברק": true, "בור": true, "באר": true, "אולם": true, "בארי": true, "כופה": true, "מפרק": true, "גרש": true, "מסה": true, "מוביל": true, "קורונה": true, "הוליווד": true, "אליזבת": true, "סירת": true, "קורה": true, "רומני": true, "רני": true, "מרידה": true, "נים": true, "ליל": true, "טור": true, "מעץ": true, "חלם": true, "נגף": true, "חמד": true, "יורק": true, "דרבי": true,
	// Arabic: everyday words that are also names of places.
	"صور": true, "الصور": true, "العين": true, "الباب": true, "عالية": true, "يهود": true, "الجديد": true, "الجديدة": true, "دوري": true, "بحري": true, "سيول": true, "مشهد": true, "ميدان": true, "مدان": true, "خفي": true, "لوم": true, "ليل": true, "هام": true, "كيل": true, "حصار": true, "الحي": true, "العلم": true, "المدينة": true, "مدينة": true, "دولة": true, "سنة": true, "سن": true, "جنة": true, "عنه": true, "بن": true, "الأم": true, "آمل": true, "أمان": true, "الجزيرة": true, "بلد": true, "الثورة": true, "ثورة": true, "الحراك": true, "السلمية": true, "سلمية": true, "قارة": true, "حديثة": true, "الشهداء": true, "الوقف": true, "وقف": true, "سلطات": true, "الطرف": true, "الوجه": true, "الساحل": true, "الصف": true, "الشروق": true, "العبور": true, "الكردي": true, "الخارجة": true, "الضواحي": true, "الحمام": true, "الزهور": true, "البرج": true, "القبة": true, "النقاط الخمس": true, "الجميل": true, "الخضراء": true, "الفحم": true, "القاسم": true, "الهندية": true, "الشامية": true, "السويدية": true, "سويدية": true, "عثمانية": true, "عشاق": true, "معسكر": true, "سعيدة": true, "خالص": true, "سراب": true, "محلات": true, "نور": true, "قوم": true, "قدس": true, "دير": true, "شوط": true, "شط": true, "بابل": true, "بشري": true, "تربة": true, "كريمة": true, "بركان": true, "سلالة": true, "هجين": true, "زرقاء": true, "الشفا": true, "الخبراء": true, "قصور": true, "طراز": true, "بار": true, "تاما": true, "تامة": true, "نارا": true, "ستون": true, "منا": true, "انتبه": true, "قبو": true, "بسيط": true, "البسيط": true, "سبي": true, "ورود": true, "روم": true, "جنان": true, "ديلي": true, "ديربي": true, "هوليوود": true, "كورونا": true, "تويوتا": true, "كيتو": true, "بورصة": true, "إبادة": true, "عقبة": true, "بركة": true, "سحاب": true, "ساري": true, "صفوي": true, "آنفا": true, "مكن": true, "ديانا": true, "رياض": true, "بشار": true, "رشيد": true, "جاسم": true, "فلاديمير": true, "سالم": true, "سارة": true, "سار": true, "بول": true, "ماري": true, "بندر": true, "جاكسون": true, "إليزابيث": true, "ألباني": true, "براك": true, "ليو": true, "ريو": true, "جان": true, "مان": true, "دوما": true, "أشرف": true, "مالي": true, "هند": true, "لاد": true, "ورونا": true, "ريم": true, "لاول": true, "ارين": true, "مرفا": true, "تاني": true, "المنشاة": true, "الأبي": true, "البلا": true, "اريئيل": true, "صهيون": true, "صلاح الدين": true, "روستوف": true,
}

// governmentVerbs follow a capital that stands for its government ("Moscow vows", "Kyiv says",
// "Moscow launches", "Москва заявила", "Kijów ostrzega"): the report did not happen there. An
// event in the capital reads "in Moscow" or "Moscow hit by", with no such verb after the name.
var governmentVerbs = map[string]map[string]bool{
	"en": wordSet(`says said say vows vowed warns warned claims claimed denies denied accuses accused demands
		demanded rejects rejected insists insisted threatens threatened announces announced confirms confirmed
		condemns condemned urges urged blames blamed slams pledges pledged promises promised refuses refused
		agrees agreed responds responded wants seeks signals hopes expects plans calls summons expels recalls
		protests welcomes launches launched strikes fires fired sends sent deploys deployed attacks attacked
		targets targeted terrorising terrorizing escalates orders ordered tells told backs bans`),
	"uk": wordSet(`заявляє заявила заявив заявили каже стверджує погрожує вимагає звинувачує попереджає
		відкидає обіцяє пообіцяла наполягає відповіла погодилася визнала засудила атакує тероризує
		запускає відправляє`),
	"pl": wordSet(`twierdzi mówi ostrzega zapowiada żąda oskarża grozi odrzuca zapewnia domaga potwierdza
		zaprzecza apeluje deklaruje odpowiada potępia atakuje uderza wysyła terroryzuje`),
	"ru": wordSet(`заявил заявила заявляет ответил ответила обвинил обвинила обвиняет пригрозил пригрозила предупредил предупредила предупреждает потребовал потребовала требует отверг отвергла опроверг опровергла отрицает осудил осудила призвал призвала призывает пообещал пообещала назвал назвала признал признала выслал выслала отказался отказалась настаивает утверждает атакует`),
	"he": wordSet(`אומרת אמרה מסרה מודיעה הודיעה מצהירה הצהירה מזהירה הזהירה מאיימת איימה טוענת טענה מכחישה הכחישה מאשימה האשימה דורשת דרשה דוחה דחתה מאשרת אישרה מגנה גינתה מגיבה הגיבה קוראת קראה מבטיחה הבטיחה נשבעה מסרבת סירבה תוקפת תקפה משגרת שיגרה שולחת שלחה`),
	"ar": wordSet(`تقول تؤكد تحذر تنفي تتهم تطالب ترفض تدين تعلن ترد تهدد تتوعد تستدعي تطرد ترحب تدعو تتعهد توافق تنتقد تشن تطلق ترسل تلوح تدافع تبحث قالت أكدت حذرت نفت اتهمت طالبت رفضت أدانت أعلنت هددت توعدت استدعت دعت شنت أطلقت`),
}

// speaksFor is whether a verb a government says or decides with follows the capital named at
// words[at:at+n], or, in Arabic, where the verb often comes first ("قالت موسكو"), precedes it.
func speaksFor(words []string, at, n int, lang string) bool {
	verbs := governmentVerbs[lang]
	// The verb may carry a prefix too: "وقالت موسكو", "and Moscow said".
	isVerb := func(w string) bool {
		return slices.ContainsFunc(forms(w, lang), func(f string) bool { return verbs[f] })
	}
	if next := at + n; next < len(words) && isVerb(words[next]) {
		return true
	}
	return lang == "ar" && at > 0 && isVerb(words[at-1])
}

// contextPhrases name a country as demonyms do, in more than one word.
var contextPhrases = map[string]string{
	"الدعم السريع": "SD", // the Rapid Support Forces, fighting in Sudan
}

// notPlacePhrases hold a place's name but are not the place: the White House is not El Obeid
// ("الأبيض"), the Quds Force not Jerusalem. They are found as names and then ignored, so the place
// inside them is not found either.
var notPlacePhrases = []string{
	"البيت الأبيض", "القوة القاهرة", "فيلق القدس", "سرايا القدس", "القدس العربي", "الضفة الأخرى",
	"أمريكا اللاتينية", "أمريكا الجنوبية",
}

// Gazetteer finds the countries and places a report names.
type Gazetteer struct {
	countries map[string][]*nameEntry // first word of a name → names
	places    map[string][]*nameEntry
	stems     map[string][]*nameEntry // inflected languages: a name's stem → names
	countryOf map[string]bool         // names that are a country's, so a city of that name is not taken
}

type nameEntry struct {
	words   []string
	cc      string // country entries
	place   *GazetteerPlace
	kind    string
	capsReq bool // short alias: the text must write it in capitals
}

var (
	defaultGazetteer     *Gazetteer
	defaultGazetteerOnce sync.Once
)

// DefaultGazetteerData is the embedded gazetteer, as data.
func DefaultGazetteerData() GazetteerData {
	zr, err := gzip.NewReader(bytes.NewReader(gazetteerGz))
	if err != nil {
		panic(err)
	}
	var data GazetteerData
	if err := json.NewDecoder(zr).Decode(&data); err != nil {
		panic(err)
	}
	return data
}

// DefaultGazetteer is the embedded gazetteer, indexed.
func DefaultGazetteer() *Gazetteer {
	defaultGazetteerOnce.Do(func() { defaultGazetteer = NewGazetteer(DefaultGazetteerData()) })
	return defaultGazetteer
}

// NewGazetteer indexes gazetteer data.
func NewGazetteer(data GazetteerData) *Gazetteer {
	g := &Gazetteer{countries: map[string][]*nameEntry{}, places: map[string][]*nameEntry{}, stems: map[string][]*nameEntry{}, countryOf: map[string]bool{}}
	for _, c := range data.Countries {
		names := append(slices.Clone(c.Names), countryAliases[c.CC]...)
		for _, n := range names {
			words := Words(n)
			if len(words) == 0 || notPlaces[strings.Join(words, " ")] {
				continue
			}
			e := &nameEntry{words: words, cc: c.CC, capsReq: len([]rune(strings.ReplaceAll(n, ".", ""))) <= 3}
			g.countries[words[0]] = append(g.countries[words[0]], e)
			g.countryOf[strings.Join(words, " ")] = true
			if len(words) == 1 {
				for _, s := range stemsOf(words[0]) {
					g.stems[s] = append(g.stems[s], e)
				}
			}
		}
	}
	add := func(p *GazetteerPlace, kind string) {
		primary := Words(p.Name)
		for i, n := range append([]string{p.Name}, p.Alt...) {
			words := Words(n)
			key := strings.Join(words, " ")
			if len(words) == 0 || notPlaces[key] {
				continue
			}
			// "Abbas" for Fort Abbas is part of a name, not a name: it would catch people. The
			// regions' names are chosen by hand ("Gaza" for the Gaza Strip), so they all count.
			if kind == "city" && i > 0 && len(words) < len(primary) && partOf(words, primary) {
				continue
			}
			e := &nameEntry{words: words, place: p, kind: kind}
			g.places[words[0]] = append(g.places[words[0]], e)
			if len(words) == 1 {
				for _, s := range stemsOf(words[0]) {
					g.stems[s] = append(g.stems[s], e)
				}
			}
		}
	}
	for _, phrase := range notPlacePhrases {
		if words := Words(phrase); len(words) > 0 {
			g.places[words[0]] = append(g.places[words[0]], &nameEntry{words: words, kind: "none"})
		}
	}
	for i := range data.Places {
		add(&data.Places[i], "city")
	}
	for i := range data.Regions {
		add(&data.Regions[i], "region")
	}
	return g
}

// Locate returns the countries a text names and the places it happened, resolved with the
// countries the feed covers as hints. lang switches on case-ending stems for Ukrainian, Russian
// and Polish, and the prefixes Arabic and Hebrew attach to names.
func (g *Gazetteer) Locate(text, lang string, hints []string) (countries []string, places []Place) {
	orig, words, hyphened := tokens(text)
	inflected := lang == "uk" || lang == "ru" || lang == "pl"
	type hit struct {
		entries []*nameEntry
		at, n   int
		// declined is a match by stem: "Москву", not "Москва". A declined capital is what something
		// happens to ("Москву атаковал дрон"); only the name as written can be its government speaking.
		declined bool
	}
	var countryHits, placeHits []hit
	context := map[string]bool{}
	for _, w := range words {
		for _, f := range forms(w, lang) {
			for stem, cc := range demonyms {
				if strings.HasPrefix(f, stem) {
					context[cc] = true
				}
			}
		}
	}
	if len(contextPhrases) > 0 {
		all := wordForms(words, lang)
		for phrase, cc := range contextPhrases {
			if contains(all, Words(phrase)) {
				context[cc] = true
			}
		}
	}
	for i := 0; i < len(words); {
		if !startsUpper(orig[i]) || (inflected && isFirstName(words[i], lang)) {
			i++
			continue
		}
		best := hit{}
		// Longest name first; a country's name wins over a city of the same name. In Arabic and
		// Hebrew the first word may carry a prefix ("بغزة", "בעזה"): each shorter form is tried.
		firsts := forms(words[i], lang)
		for _, first := range firsts {
			rest := append([]string{first}, words[i+1:]...)
			for _, e := range g.countries[first] {
				if len(e.words) > best.n && matchWords(rest, e.words) && (!e.capsReq || allUpper(orig[i])) {
					best = hit{entries: []*nameEntry{e}, at: i, n: len(e.words)}
				}
			}
		}
		if best.n > 0 {
			countryHits = append(countryHits, best)
			i += best.n
			continue
		}
		var found []*nameEntry
		longest := 0
		declined := false
		for _, first := range firsts {
			rest := append([]string{first}, words[i+1:]...)
			for _, e := range g.places[first] {
				if !matchWords(rest, e.words) {
					continue
				}
				if len(e.words) > longest {
					longest, found = len(e.words), nil
				}
				if len(e.words) == longest && !slices.Contains(found, e) {
					found = append(found, e)
				}
			}
		}
		if longest == 0 && inflected {
			if entries := g.byStem(words[i], lang); len(entries) > 0 {
				if entries[0].place == nil {
					countryHits = append(countryHits, hit{entries: entries[:1], at: i, n: 1})
					i++
					continue
				}
				found, longest = entries, 1
				declined = true
			}
		}
		if longest > 0 && !g.countryOf[strings.Join(words[i:i+longest], " ")] {
			// Never part of a hyphenated word: "Novhorod-Siverskyi" is not Novgorod, and
			// "Moscow-backed" forces are not in Moscow.
			if !(i > 0 && hyphened[i-1]) && !hyphened[i+longest-1] {
				placeHits = append(placeHits, hit{entries: found, at: i, n: longest, declined: declined})
			}
			i += longest
			continue
		}
		i++
	}

	named := map[string]bool{}
	for _, h := range countryHits {
		cc := h.entries[0].cc
		if !named[cc] {
			named[cc] = true
			countries = append(countries, cc)
		}
	}
	for cc := range named {
		context[cc] = true
	}
	for _, cc := range hints {
		context[cc] = true
	}
	seen := map[*GazetteerPlace]bool{}
	for _, h := range placeHits {
		p := resolve(h.entries, context)
		if p == nil || seen[p] || len(places) >= 5 || (p.Capital && !h.declined && speaksFor(words, h.at, h.n, lang)) {
			continue
		}
		seen[p] = true
		kind := "city"
		for _, e := range h.entries {
			if e.place == p {
				kind = e.kind
			}
		}
		places = append(places, Place{Name: p.Name, CC: p.CC, Lat: p.Lat, Lon: p.Lon, Kind: kind})
		if p.CC != "" && !named[p.CC] {
			named[p.CC] = true
			countries = append(countries, p.CC)
		}
	}
	return countries, places
}

// resolve picks the place a name means, or nil when the text does not say enough: a place in a
// country the text or the feed names comes first; otherwise a region, or a city that is the only
// one of its name, not an everyday word, and a capital or big enough to be known by name alone.
func resolve(entries []*nameEntry, context map[string]bool) *GazetteerPlace {
	var best *GazetteerPlace
	for _, e := range entries {
		p := e.place
		if p == nil {
			continue
		}
		if e.kind == "region" {
			return p
		}
		if context[p.CC] && (best == nil || !context[best.CC] || p.Pop > best.Pop) {
			best = p
		}
	}
	if best != nil {
		return best
	}
	// With nothing to go on, a name must mean one place, and a place known by name alone: a capital
	// or a big city, by its own name or a common other one (Kijów).
	distinct := map[*GazetteerPlace]bool{}
	for _, e := range entries {
		if e.place != nil {
			distinct[e.place] = true
		}
	}
	// A capital or a big city also outweighs namesakes a tenth its size: GeoNames gives "الرياض"
	// to a village in Egypt as well as to Riyadh.
	var known *GazetteerPlace
	for p := range distinct {
		if !p.Ambiguous && (p.Capital || p.Pop >= knownByName) && (known == nil || p.Pop > known.Pop) {
			known = p
		}
	}
	if known == nil {
		return nil
	}
	for p := range distinct {
		if p != known && p.Pop*10 > known.Pop {
			return nil
		}
	}
	return known
}

// knownByName is how big a city must be to be believed with no country to go on: smaller names
// collide with surnames ("Henderson" in a report on Syria).
const knownByName = 500_000

func isFirstName(word, lang string) bool {
	for _, s := range tokenStems(word, lang) {
		if firstNames[s] {
			return true
		}
		for name := range firstNames {
			if strings.HasPrefix(name, s) && len([]rune(s)) >= len([]rune(name))-2 {
				return true
			}
		}
	}
	return false
}

// partOf is whether words appear inside name as a run.
func partOf(words, name []string) bool {
	for i := 0; i+len(words) <= len(name); i++ {
		if slices.Equal(name[i:i+len(words)], words) {
			return true
		}
	}
	return false
}

// byStem finds a word of inflected text by its stems, a country before a place.
func (g *Gazetteer) byStem(word, lang string) []*nameEntry {
	for _, s := range tokenStems(word, lang) {
		entries := g.stems[s]
		if len(entries) == 0 {
			continue
		}
		for _, e := range entries {
			if e.place == nil {
				return []*nameEntry{e}
			}
		}
		return entries
	}
	return nil
}

// tokens splits text like Words, keeping each word's original spelling beside its lowercase form
// and whether a hyphen joins it to the next word ("Novhorod-Siverskyi", "Moscow-backed").
func tokens(text string) (orig, lower []string, hyphened []bool) {
	text = normalizeScripts(strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'").Replace(text))
	start, end := -1, -1
	for i, r := range text {
		if wordRune(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			orig, hyphened = append(orig, text[start:i]), append(hyphened, false)
			start, end = -1, i
		}
		if (r == '-' || r == '‐' || r == '־') && i == end {
			if next, _ := utf8.DecodeRuneInString(text[i+utf8.RuneLen(r):]); wordRune(next) {
				hyphened[len(hyphened)-1] = true
			}
		}
	}
	if start >= 0 {
		orig, hyphened = append(orig, text[start:]), append(hyphened, false)
	}
	lower = make([]string, len(orig))
	for i, w := range orig {
		// An apostrophe at either end is a quotation mark, as in Words.
		w = strings.Trim(w, "'")
		orig[i] = w
		lower[i] = strings.ToLower(w)
		// "Kharkiv's" is Kharkiv.
		lower[i] = strings.TrimSuffix(lower[i], "'s")
	}
	return orig, lower, hyphened
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || unicode.Is(unicode.Mn, r)
}

func matchWords(words, name []string) bool {
	if len(words) < len(name) {
		return false
	}
	return slices.Equal(words[:len(name)], name)
}

// startsUpper is true for a capitalised word, and for any word in a script without case.
func startsUpper(w string) bool {
	for _, r := range w {
		return unicode.IsUpper(r) || !unicode.IsLower(r)
	}
	return false
}

func allUpper(w string) bool {
	for _, r := range w {
		if unicode.IsLower(r) {
			return false
		}
	}
	return true
}

var (
	ukEndings = []string{"ями", "ами", "ові", "еві", "ому", "ого", "ах", "ях", "ою", "ею", "ом", "ем", "ій", "ої", "а", "я", "у", "ю", "і", "и", "е", "о", "є"}
	plEndings = []string{"owie", "ach", "ami", "owi", "iem", "ie", "em", "ą", "ę", "a", "u", "y", "i", "e", "o"}
	// Russian has Ukrainian's endings and its own: Москвы, Москвой, Россией, Сумам, Беларусью.
	ruEndings = append(slices.Clone(ukEndings), "ой", "ей", "ам", "ью", "ы")
)

// stemsOf are the keys a one-word name is also found by in inflected text: without its last
// vowel, and with the vowel alternations of Ukrainian (Харків → Харкова) and Polish (Kijów →
// Kijowie). Stems shorter than four letters are dropped, except in Cyrillic, where names like Суми
// are short and a capitalised three-letter stem is still a name.
func stemsOf(name string) []string {
	var out []string
	add := func(s string) {
		if len([]rune(s)) >= minStem(s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	add(name)
	for _, alt := range []struct{ from, to string }{{"ів", "ов"}, {"їв", "єв"}, {"ів", "ев"}, {"ów", "ow"}} {
		if s, ok := strings.CutSuffix(name, alt.from); ok {
			add(s + alt.to)
		}
	}
	runes := []rune(name)
	// Without the last vowel, or the soft sign or й: Ізраїль → Ізраїлю, Израиль → Израиля, Китай → Китая.
	if len(runes) >= 4 && strings.ContainsRune("аяоеиіуюєaeiouyąęьй", runes[len(runes)-1]) {
		add(string(runes[:len(runes)-1]))
	}
	return out
}

// tokenStems are the forms a word of inflected text is looked up by: itself, and without each
// case ending it has, longest first.
func tokenStems(word, lang string) []string {
	endings := plEndings
	switch lang {
	case "uk":
		endings = ukEndings
	case "ru":
		endings = ruEndings
	}
	out := []string{word}
	for _, e := range endings {
		if s, ok := strings.CutSuffix(word, e); ok && len([]rune(s)) >= minStem(s) {
			out = append(out, s)
		}
	}
	return out
}

func minStem(s string) int {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return 3
		}
		break
	}
	return 4
}
