package news

import (
	"slices"
	"strings"
)

// Category is what kind of danger a report is about. A report can be several.
type Category string

const (
	Attack         Category = "attack"         // strikes, missiles, drones, shelling, explosions
	Fighting       Category = "fighting"       // ground combat, offensives, sieges
	Casualties     Category = "casualties"     // people killed or wounded
	Infrastructure Category = "infrastructure" // power, water, communications, fuel
	Emergency      Category = "emergency"      // evacuations, curfews, martial law, sirens, mobilisation
	Escalation     Category = "escalation"     // invasion, nuclear, chemical, war declared
	Calming        Category = "calming"        // ceasefire, truce, talks: lowers the reading
	Humanitarian   Category = "humanitarian"   // refugees, displacement, hunger, aid
)

// A term is a word or a phrase, written as the words Words produces (a hyphen splits words, so
// "cease-fire" is written "cease fire"). A word ending in * is a stem and matches any word that
// starts with it, so "missile*" counts "missiles" and "ракет*" counts "ракети" and "ракетою"; stems are
// kept long enough not to catch everyday words ("наступ*" would also be "next", so the forms are
// listed instead). Weights add up; urgent terms mark a report urgent unless it is hedged.
type termDef struct {
	text   string
	weight int
	cat    Category
	urgent bool
}

type term struct {
	words  []string
	weight int
	cat    Category
	urgent bool
}

// Lexicon reads the danger in one language.
type Lexicon struct {
	lang   string
	terms  []term
	hedges []term
}

func compile(lang string, defs []termDef, hedges []string) *Lexicon {
	l := &Lexicon{lang: lang}
	for _, d := range defs {
		l.terms = append(l.terms, term{words: strings.Fields(normalizeScripts(strings.ToLower(d.text))), weight: d.weight, cat: d.cat, urgent: d.urgent})
	}
	for _, h := range hedges {
		l.hedges = append(l.hedges, term{words: strings.Fields(normalizeScripts(strings.ToLower(h)))})
	}
	return l
}

// Reading is the lexicon's verdict on one report.
type Reading struct {
	// Severity is 0–100: the weights of the terms found, each counted once, squashed so one strong
	// word leans and several agreeing words approach the top. Calming words subtract.
	Severity   int
	Urgent     bool
	Hedged     bool
	Categories []Category
}

// squash turns a weight sum into 0–100: raw / (raw + squashK).
const squashK = 6

// Read scores a report's text.
func (l *Lexicon) Read(text string) Reading {
	words := wordForms(Words(text), l.lang)
	var r Reading
	raw := 0
	urgent := false
	seen := map[Category]bool{}
	for _, t := range l.terms {
		if !contains(words, t.words) {
			continue
		}
		raw += t.weight
		urgent = urgent || t.urgent
		if !seen[t.cat] {
			seen[t.cat] = true
			r.Categories = append(r.Categories, t.cat)
		}
	}
	for _, h := range l.hedges {
		if contains(words, h.words) {
			r.Hedged = true
			break
		}
	}
	if r.Hedged {
		raw /= 2
	}
	r.Urgent = urgent && !r.Hedged
	r.Severity = severityOf(raw)
	return r
}

// ReadHeadline reads a report: the headline's terms count fully, terms only its summary adds
// count half, so a long briefing does not outweigh what the headline says happened.
func (l *Lexicon) ReadHeadline(title, summary string) Reading {
	head := l.Read(title)
	if summary == "" {
		return head
	}
	all := l.Read(title + ". " + summary)
	headRaw, allRaw := rawOf(head.Severity), rawOf(all.Severity)
	r := all
	r.Severity = severityOf(headRaw + (allRaw-headRaw)/2)
	r.Urgent = head.Urgent || (all.Urgent && r.Severity >= 50)
	return r
}

// rawOf inverts the squash, closely enough to add readings.
func rawOf(severity int) int {
	if severity <= 0 {
		return 0
	}
	if severity >= 100 {
		return 100
	}
	return (severity*squashK + (100-severity)/2) / (100 - severity)
}

func severityOf(raw int) int {
	if raw <= 0 {
		return 0
	}
	return (100*raw + (raw+squashK)/2) / (raw + squashK)
}

// Words lowercases a text and splits it on anything that is not a letter, a digit or an apostrophe
// inside a word, so "sell-off" and "air-raid" read as their phrases and "зв'язок" stays whole.
func Words(text string) []string {
	text = normalizeScripts(strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'").Replace(strings.ToLower(text)))
	var out []string
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !wordRune(r) }) {
		// An apostrophe at either end is a quotation mark: 'Missile strike' is missile strike.
		if w = strings.Trim(w, "'"); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// wordForms is each word with the shorter forms it may take once its prefixes are off (Arabic
// and Hebrew; other languages keep the word alone).
func wordForms(words []string, lang string) [][]string {
	out := make([][]string, len(words))
	for i, w := range words {
		out[i] = forms(w, lang)
	}
	return out
}

// contains reports whether the phrase occurs anywhere in words.
func contains(words [][]string, phrase []string) bool {
	for i := 0; i+len(phrase) <= len(words); i++ {
		if matchAt(words[i:i+len(phrase)], phrase) {
			return true
		}
	}
	return false
}

func matchAt(words [][]string, phrase []string) bool {
	for j, p := range phrase {
		if !slices.ContainsFunc(words[j], func(w string) bool { return matchTerm(w, p) }) {
			return false
		}
	}
	return true
}

// matchTerm is whether a word is a term's word: the same, or starting with its stem.
func matchTerm(w, p string) bool {
	if stem, ok := strings.CutSuffix(p, "*"); ok {
		return strings.HasPrefix(w, stem)
	}
	return w == p
}

// LexiconFor returns the lexicon of a language, or nil when there is none yet: such reports are
// kept for their places but carry no severity.
func LexiconFor(lang string) *Lexicon {
	return lexicons[lang]
}

var lexicons = map[string]*Lexicon{
	"en": compile("en", english, []string{
		"reportedly", "allegedly", "unconfirmed", "rumour*", "rumor*", "may", "might", "could", "possible", "possibly",
		"claim", "claims", "claimed", "unverified",
	}),
	"uk": compile("uk", ukrainian, []string{
		"ймовірно", "імовірно", "можливо", "нібито", "може", "можуть", "неофіційн*", "непідтверджен*", "чутк*",
	}),
	"pl": compile("pl", polish, []string{
		"prawdopodobnie", "możliwe", "możliwy", "podobno", "rzekomo", "niepotwierdzon*", "może", "mogą", "plotk*",
	}),
	"ru": compile("ru", russian, []string{
		"предположительно", "якобы", "вероятн*", "возможно", "возможный", "возможная", "возможное", "возможные", "возможных", "возможного", "возможной", "может", "могут", "мог", "могла", "могли", "могло", "видимо", "по видимому", "неподтвержденн*", "неофициальн*", "слух*",
	}),
	"he": compile("he", hebrew, []string{
		"לכאורה", "כנראה", "ככל הנראה", "ייתכן", "יתכן", "אולי", "עלול*", "עשוי*", "אפשרי*", "חשד", "חשש", "דיווח", "דיווחים", "שמוע*", "טוען", "טוענת", "טוענים", "נטען", "טענת", "טען כי",
	}),
	"ar": compile("ar", arabic, []string{
		"قد", "ربما", "محتمل*", "احتمال*", "يحتمل", "مرجح*", "يرجح", "يعتقد", "يبدو", "مزعوم*", "مزاعم", "يزعم", "تزعم", "أنباء عن", "تقارير عن", "غير مؤكد*", "شائعات", "إشاعات",
	}),
}

var english = []termDef{
	// Attacks from the air and from afar.
	{"airstrike*", 4, Attack, true}, {"air strike*", 4, Attack, true}, {"missile*", 3, Attack, false},
	{"missile strike*", 2, Attack, true}, {"ballistic", 3, Attack, true}, {"cruise missile*", 2, Attack, false},
	{"rocket*", 3, Attack, false}, {"drone*", 3, Attack, false}, {"drone strike*", 2, Attack, true},
	{"shelling", 3, Attack, false}, {"shelled", 3, Attack, false}, {"artillery", 3, Attack, false},
	{"bombard*", 3, Attack, false}, {"bombing*", 3, Attack, false}, {"bombed", 3, Attack, false},
	{"glide bomb*", 3, Attack, false}, {"explosion*", 3, Attack, false}, {"blast*", 2, Attack, false},
	{"exploded", 2, Attack, false}, {"attack", 2, Attack, false}, {"attacks", 2, Attack, false},
	{"attacked", 2, Attack, false}, {"intercept*", 2, Attack, false}, {"air defence*", 2, Attack, false},
	{"air defense*", 2, Attack, false}, {"shot down", 2, Attack, false}, {"barrage*", 3, Attack, false},
	// Ground fighting.
	{"offensive", 3, Fighting, false}, {"counteroffensive", 3, Fighting, false}, {"assault*", 2, Fighting, false},
	{"clash*", 2, Fighting, false}, {"fighting", 2, Fighting, false}, {"battle*", 2, Fighting, false},
	{"frontline*", 2, Fighting, false}, {"front line*", 2, Fighting, false}, {"incursion*", 3, Fighting, false},
	{"siege", 3, Fighting, false}, {"besieged", 3, Fighting, false}, {"encircle*", 3, Fighting, false},
	{"captured", 2, Fighting, false}, {"gunfire", 2, Fighting, false}, {"gunmen", 2, Fighting, false},
	{"troops", 1, Fighting, false}, {"tanks", 1, Fighting, false}, {"militia*", 1, Fighting, false},
	{"insurgent*", 1, Fighting, false}, {"rebels", 1, Fighting, false}, {"paramilitary", 2, Fighting, false},
	{"sniper*", 2, Fighting, false}, {"raid", 2, Fighting, false}, {"raids", 2, Fighting, false},
	// People killed or wounded.
	{"killed", 3, Casualties, false}, {"kills", 3, Casualties, false}, {"kill", 2, Casualties, false},
	{"dead", 2, Casualties, false}, {"deaths", 2, Casualties, false}, {"died", 2, Casualties, false},
	{"death toll", 3, Casualties, false}, {"wounded", 2, Casualties, false}, {"injured", 2, Casualties, false},
	{"injuring", 2, Casualties, false}, {"casualt*", 3, Casualties, false}, {"civilians", 1, Casualties, false},
	{"massacre*", 4, Casualties, true}, {"mass grave*", 3, Casualties, false}, {"bodies", 2, Casualties, false},
	{"hostage*", 3, Casualties, false},
	// Infrastructure.
	{"blackout*", 3, Infrastructure, false}, {"power cut*", 3, Infrastructure, false}, {"power outage*", 3, Infrastructure, false},
	{"outage*", 2, Infrastructure, false}, {"power grid", 2, Infrastructure, false}, {"power plant*", 2, Infrastructure, false},
	{"power station*", 2, Infrastructure, false}, {"energy infrastructure", 3, Infrastructure, false}, {"electricity", 1, Infrastructure, false},
	{"water supply", 2, Infrastructure, false}, {"internet shutdown*", 3, Infrastructure, false}, {"communications", 1, Infrastructure, false},
	{"fuel shortage*", 2, Infrastructure, false}, {"dam", 2, Infrastructure, false}, {"hospital*", 2, Infrastructure, false},
	// Emergency measures.
	{"evacuat*", 3, Emergency, false}, {"evacuation order*", 2, Emergency, true}, {"curfew*", 3, Emergency, false},
	{"martial law", 4, Emergency, true}, {"mobilisation", 3, Emergency, false}, {"mobilization", 3, Emergency, false},
	{"conscription", 2, Emergency, false}, {"air raid*", 4, Emergency, true}, {"siren*", 3, Emergency, false},
	{"bomb shelter*", 2, Emergency, false}, {"state of emergency", 3, Emergency, false},
	// Escalation.
	{"invasion", 4, Escalation, true}, {"invade*", 4, Escalation, true}, {"nuclear", 4, Escalation, false},
	{"radiation", 4, Escalation, false}, {"radioactive", 4, Escalation, false}, {"chemical weapon*", 5, Escalation, true},
	{"chemical attack*", 5, Escalation, true}, {"dirty bomb*", 5, Escalation, true}, {"declares war", 5, Escalation, true},
	{"declaration of war", 5, Escalation, true}, {"escalat*", 2, Escalation, false}, {"retaliat*", 2, Escalation, false},
	{"ultimatum", 3, Escalation, false}, {"massing", 3, Escalation, false}, {"full scale", 2, Escalation, false},
	// What calms: it subtracts.
	{"ceasefire*", -3, Calming, false}, {"cease fire*", -3, Calming, false}, {"truce*", -3, Calming, false},
	{"peace talks", -2, Calming, false}, {"peace deal*", -3, Calming, false}, {"peace agreement*", -3, Calming, false},
	{"negotiat*", -1, Calming, false}, {"de escalat*", -3, Calming, false}, {"deescalat*", -3, Calming, false},
	{"prisoner exchange*", -1, Calming, false}, {"prisoner swap*", -1, Calming, false}, {"withdrawal", -1, Calming, false},
	// People in need.
	{"refugee*", 1, Humanitarian, false}, {"displace*", 2, Humanitarian, false}, {"famine", 3, Humanitarian, false},
	{"starvation", 3, Humanitarian, false}, {"hunger", 2, Humanitarian, false}, {"humanitarian", 1, Humanitarian, false},
	{"aid convoy*", 1, Humanitarian, false}, {"shortage*", 1, Humanitarian, false}, {"cholera", 2, Humanitarian, false},
}

var ukrainian = []termDef{
	{"ракет*", 3, Attack, false}, {"ракетн* удар*", 2, Attack, true}, {"балістик*", 3, Attack, true},
	{"балістичн*", 3, Attack, true}, {"крилат* ракет*", 2, Attack, false}, {"дрон*", 3, Attack, false},
	{"шахед*", 3, Attack, false}, {"бпла", 3, Attack, false}, {"безпілотник*", 3, Attack, false},
	{"обстріл*", 3, Attack, false}, {"артилері*", 3, Attack, false}, {"бомбардуван*", 3, Attack, false},
	{"авіабомб*", 3, Attack, false}, {"каб", 3, Attack, false}, {"каби", 3, Attack, false}, {"кабами", 3, Attack, false},
	{"вибух*", 3, Attack, false}, {"удар", 2, Attack, false}, {"удари", 2, Attack, false}, {"ударів", 2, Attack, false},
	{"ударом", 2, Attack, false}, {"атак*", 2, Attack, false}, {"атакува*", 2, Attack, false}, {"ппо", 2, Attack, false},
	{"збит*", 2, Attack, false}, {"збили", 2, Attack, false}, {"повітрян* тривог*", 4, Emergency, true},
	{"наступ", 3, Fighting, false}, {"наступу", 3, Fighting, false}, {"наступі", 3, Fighting, false},
	{"контрнаступ*", 3, Fighting, false}, {"штурм*", 3, Fighting, false}, {"бої", 2, Fighting, false}, {"боїв", 2, Fighting, false},
	{"бойов*", 2, Fighting, false}, {"фронт*", 2, Fighting, false}, {"оточен*", 3, Fighting, false},
	{"захопил*", 2, Fighting, false}, {"окупант*", 1, Fighting, false}, {"окупован*", 1, Fighting, false},
	{"загинул*", 3, Casualties, false}, {"загинув", 3, Casualties, false}, {"загибл*", 3, Casualties, false},
	{"вбит*", 3, Casualties, false}, {"вбили", 3, Casualties, false}, {"поранен*", 2, Casualties, false},
	{"постражда*", 2, Casualties, false}, {"жертв*", 3, Casualties, false}, {"цивільн*", 1, Casualties, false},
	{"знеструм*", 3, Infrastructure, false}, {"відключен*", 2, Infrastructure, false}, {"блекаут*", 3, Infrastructure, false},
	{"без світла", 2, Infrastructure, false}, {"енергетичн*", 2, Infrastructure, false}, {"електроенерг*", 1, Infrastructure, false},
	{"водопостачан*", 2, Infrastructure, false}, {"лікарн*", 2, Infrastructure, false},
	{"евакуац*", 3, Emergency, false}, {"евакуюва*", 3, Emergency, false}, {"примусов* евакуац*", 2, Emergency, true},
	{"комендантськ* годин*", 3, Emergency, false}, {"воєнн* стан*", 3, Emergency, false}, {"мобілізац*", 3, Emergency, false},
	{"укритт*", 2, Emergency, false}, {"сирен*", 3, Emergency, false},
	{"вторгнен*", 4, Escalation, true}, {"ядерн*", 4, Escalation, false}, {"радіац*", 4, Escalation, false},
	{"хімічн* зброї", 5, Escalation, true}, {"хімічн* зброя", 5, Escalation, true}, {"ескалац*", 2, Escalation, false},
	{"припинення вогню", -3, Calming, false}, {"перемир*", -3, Calming, false}, {"переговор*", -2, Calming, false},
	{"обмін полоненими", -1, Calming, false}, {"мирн* угод*", -3, Calming, false},
	{"біженц*", 1, Humanitarian, false}, {"переселенц*", 1, Humanitarian, false}, {"гуманітарн*", 1, Humanitarian, false},
	{"голод", 2, Humanitarian, false},
}

var polish = []termDef{
	{"rakiet*", 3, Attack, false}, {"pocisk*", 3, Attack, false}, {"balistyczn*", 3, Attack, true}, {"dron*", 3, Attack, false},
	{"ostrzał*", 3, Attack, false}, {"ostrzelan*", 3, Attack, false}, {"ostrzeliwa*", 3, Attack, false}, {"artyleri*", 3, Attack, false},
	{"bombard*", 3, Attack, false}, {"bomb*", 2, Attack, false}, {"wybuch*", 3, Attack, false}, {"eksplozj*", 3, Attack, false},
	{"atak", 2, Attack, false}, {"ataku", 2, Attack, false}, {"ataki", 2, Attack, false}, {"atakach", 2, Attack, false},
	{"zaatakowa*", 2, Attack, false}, {"nalot*", 4, Attack, true}, {"zestrzel*", 2, Attack, false},
	{"obron* przeciwlotnicz*", 2, Attack, false}, {"uderzen*", 2, Attack, false},
	{"ofensyw*", 3, Fighting, false}, {"kontrofensyw*", 3, Fighting, false}, {"szturm*", 3, Fighting, false},
	{"starci*", 2, Fighting, false}, {"walki", 2, Fighting, false}, {"walk", 2, Fighting, false}, {"front*", 1, Fighting, false},
	{"okrążen*", 3, Fighting, false}, {"okupant*", 1, Fighting, false},
	{"zginęł*", 3, Casualties, false}, {"zginął", 3, Casualties, false}, {"zginęli", 3, Casualties, false}, {"zabit*", 3, Casualties, false},
	{"nie żyje", 3, Casualties, false}, {"nie żyją", 3, Casualties, false}, {"rann*", 2, Casualties, false},
	{"ofiar*", 3, Casualties, false}, {"poszkodowan*", 2, Casualties, false}, {"cywil*", 1, Casualties, false},
	{"blackout*", 3, Infrastructure, false}, {"brak prądu", 3, Infrastructure, false}, {"bez prądu", 3, Infrastructure, false},
	{"energetyczn*", 1, Infrastructure, false}, {"infrastruktur* krytyczn*", 2, Infrastructure, false}, {"szpital*", 1, Infrastructure, false},
	{"ewakuacj*", 3, Emergency, false}, {"ewakuowa*", 3, Emergency, false}, {"godzin* policyjn*", 3, Emergency, false},
	{"stan wojenny", 4, Emergency, true}, {"stan wyjątkow*", 3, Emergency, false}, {"mobilizacj*", 3, Emergency, false},
	{"schron*", 2, Emergency, false}, {"syren*", 3, Emergency, false}, {"alarm*", 2, Emergency, false},
	{"inwazj*", 4, Escalation, true}, {"jądrow*", 4, Escalation, false}, {"nuklearn*", 4, Escalation, false},
	{"promieniowan*", 4, Escalation, false}, {"broń chemiczn*", 5, Escalation, true}, {"broni chemiczn*", 5, Escalation, true},
	{"eskalacj*", 2, Escalation, false}, {"wojn*", 2, Escalation, false},
	{"zawieszeni* broni", -3, Calming, false}, {"rozejm*", -3, Calming, false}, {"rozmow* pokojow*", -2, Calming, false},
	{"negocjacj*", -1, Calming, false}, {"porozumieni* pokojow*", -3, Calming, false}, {"wymian* jeńców", -1, Calming, false},
	{"uchodźc*", 1, Humanitarian, false}, {"pomoc* humanitarn*", 1, Humanitarian, false}, {"głód", 2, Humanitarian, false},
}

var russian = []termDef{
	{"ракета*", 3, Attack, false}, {"ракеты", 3, Attack, false}, {"ракет", 3, Attack, false},
	{"ракету", 3, Attack, false}, {"ракетой", 3, Attack, false}, {"ракетн*", 3, Attack, false},
	{"ракетн* удар*", 2, Attack, true}, {"баллисти*", 3, Attack, true}, {"крылат* ракет*", 2, Attack, false},
	{"дрон*", 3, Attack, false}, {"беспилотник*", 3, Attack, false}, {"бпла", 3, Attack, false},
	{"шахед*", 3, Attack, false}, {"обстрел*", 3, Attack, false}, {"артиллери*", 3, Attack, false},
	{"бомбардировк*", 3, Attack, false}, {"авиабомб*", 3, Attack, false}, {"каб", 3, Attack, false},
	{"кабами", 3, Attack, false}, {"авиаудар*", 4, Attack, true}, {"налет*", 3, Attack, false},
	{"взрыв*", 3, Attack, false}, {"взорв*", 2, Attack, false}, {"удар*", 2, Attack, false},
	{"атак*", 2, Attack, false}, {"нападени*", 2, Attack, false}, {"теракт*", 2, Attack, false},
	{"диверси*", 2, Attack, false}, {"пво", 2, Attack, false}, {"сбит*", 2, Attack, false},
	{"сбили", 2, Attack, false}, {"массированн*", 2, Attack, false}, {"наступлени*", 3, Fighting, false},
	{"контрнаступлени*", 3, Fighting, false}, {"штурм*", 3, Fighting, false}, {"столкновени*", 2, Fighting, false},
	{"бои", 2, Fighting, false}, {"боях", 2, Fighting, false}, {"боев* действи*", 2, Fighting, false},
	{"фронта", 2, Fighting, false}, {"фронте", 2, Fighting, false}, {"прифронтов*", 2, Fighting, false},
	{"захватил*", 2, Fighting, false}, {"оккупирова*", 1, Fighting, false}, {"стрельб*", 2, Fighting, false},
	{"открыл* огонь", 2, Fighting, false}, {"вооруженн* люд*", 2, Fighting, false}, {"боевик*", 1, Fighting, false},
	{"повстанц*", 1, Fighting, false}, {"погиб*", 3, Casualties, false}, {"гибел*", 2, Casualties, false},
	{"убит*", 3, Casualties, false}, {"убил*", 3, Casualties, false}, {"жертв", 3, Casualties, false},
	{"жертвы", 3, Casualties, false}, {"ранен*", 2, Casualties, false}, {"пострада*", 2, Casualties, false},
	{"мирн* жител*", 1, Casualties, false}, {"резня", 4, Casualties, true}, {"расстрел*", 3, Casualties, false},
	{"массов* захоронени*", 3, Casualties, false}, {"заложник*", 3, Casualties, false}, {"блэкаут*", 3, Infrastructure, false},
	{"обесточ*", 3, Infrastructure, false}, {"отключен*", 2, Infrastructure, false}, {"без света", 2, Infrastructure, false},
	{"энергетическ* инфраструктур*", 3, Infrastructure, false}, {"энергообъект*", 2, Infrastructure, false}, {"энергосистем*", 2, Infrastructure, false},
	{"водоснабжени*", 2, Infrastructure, false}, {"нпз", 2, Infrastructure, false}, {"нефтебаз*", 2, Infrastructure, false},
	{"дефицит* бензин*", 2, Infrastructure, false}, {"больниц*", 1, Infrastructure, false}, {"эвакуац*", 3, Emergency, false},
	{"эвакуир*", 3, Emergency, false}, {"принудительн* эвакуац*", 2, Emergency, true}, {"комендантск* час*", 3, Emergency, false},
	{"военн* положени*", 3, Emergency, false}, {"мобилизац*", 3, Emergency, false}, {"воздушн* тревог*", 4, Emergency, true},
	{"ракетн* опасност*", 1, Emergency, true}, {"сирен*", 3, Emergency, false}, {"укрыти*", 2, Emergency, false},
	{"чрезвычайн* положени*", 3, Emergency, false}, {"режим* чрезвычайн*", 3, Emergency, false}, {"чс", 3, Emergency, false},
	{"вторжени*", 4, Escalation, true}, {"вторг*", 4, Escalation, true}, {"ядерн*", 4, Escalation, false},
	{"радиаци*", 4, Escalation, false}, {"химическ* оружи*", 5, Escalation, true}, {"химическ* атак*", 5, Escalation, true},
	{"объявил* войну", 5, Escalation, true}, {"эскалаци*", 2, Escalation, false}, {"ответн* удар*", 2, Escalation, false},
	{"ультиматум*", 3, Escalation, false}, {"прекращени* огня", -3, Calming, false}, {"перемири*", -3, Calming, false},
	{"переговор*", -2, Calming, false}, {"мирн* соглашени*", -3, Calming, false}, {"мирн* договор*", -3, Calming, false},
	{"деэскалаци*", -3, Calming, false}, {"обмен* пленн*", -1, Calming, false}, {"беженц*", 1, Humanitarian, false},
	{"переселенц*", 1, Humanitarian, false}, {"голод", 2, Humanitarian, false}, {"голода", 2, Humanitarian, false},
	{"гуманитарн*", 1, Humanitarian, false}, {"холер*", 2, Humanitarian, false},
}

var hebrew = []termDef{
	{"רקטה", 3, Attack, false}, {"רקטות", 3, Attack, false}, {"טיל", 2, Attack, false},
	{"טילים", 3, Attack, false}, {"בליסטי*", 3, Attack, true}, {"מתקפ* טילים", 2, Attack, true},
	{"כטב", 3, Attack, false}, {"רחפן", 2, Attack, false}, {"רחפנ*", 2, Attack, false},
	{"יירוט*", 2, Attack, false}, {"יורט*", 2, Attack, false}, {"שיגור*", 2, Attack, false},
	{"שוגר*", 2, Attack, false}, {"שיגרו", 2, Attack, false}, {"מטח*", 3, Attack, false},
	{"פיצוץ", 3, Attack, false}, {"פיצוצ*", 3, Attack, false}, {"מטע* נפץ", 3, Attack, false},
	{"תקיפ*", 2, Attack, false}, {"תקיפ* אוויר*", 2, Attack, true}, {"תקף", 2, Attack, false},
	{"תקפו", 2, Attack, false}, {"מתקפה", 2, Attack, false}, {"מתקפת", 2, Attack, false},
	{"פצצ*", 2, Attack, false}, {"פגז*", 3, Attack, false}, {"פגיעה ישירה", 3, Attack, false},
	{"ירי", 2, Attack, false}, {"פיגוע*", 3, Attack, false}, {"רסיס*", 2, Attack, false},
	{"הציתו", 2, Attack, false}, {"הוצת*", 2, Attack, false}, {"לחימה", 2, Fighting, false},
	{"קרבות", 2, Fighting, false}, {"תמרון קרקעי", 3, Fighting, false}, {"חילופי אש", 2, Fighting, false},
	{"פתח* אש", 2, Fighting, false}, {"מצור", 3, Fighting, false}, {"נצור*", 3, Fighting, false},
	{"חדיר*", 2, Fighting, false}, {"אירוע* ביטחוני*", 2, Fighting, false}, {"מחבל*", 2, Fighting, false},
	{"חמוש*", 2, Fighting, false}, {"נוטרל*", 2, Fighting, false}, {"הרוג", 3, Casualties, false},
	{"הרוגים", 3, Casualties, false}, {"נהרג*", 3, Casualties, false}, {"נרצח*", 3, Casualties, false},
	{"הרג", 3, Casualties, false}, {"פצוע*", 2, Casualties, false}, {"נפצע*", 2, Casualties, false},
	{"נפגע*", 2, Casualties, false}, {"חיסול*", 2, Casualties, false}, {"חוסל*", 2, Casualties, false},
	{"נפל* קרב", 3, Casualties, false}, {"קטלני*", 2, Casualties, false}, {"נקבע מות*", 2, Casualties, false},
	{"הובא* מנוחות", 2, Casualties, false}, {"גופות", 2, Casualties, false}, {"גופת", 2, Casualties, false},
	{"נחט*", 3, Casualties, false}, {"בני ערובה", 3, Casualties, false}, {"הפסק* חשמל", 3, Infrastructure, false},
	{"ללא חשמל", 2, Infrastructure, false}, {"תשתי* אנרגיה", 3, Infrastructure, false}, {"ניתוק* אינטרנט", 3, Infrastructure, false},
	{"תחנ* כוח", 2, Infrastructure, false}, {"בית חולים", 1, Infrastructure, false}, {"אזעק*", 3, Emergency, false},
	{"צבע אדום", 3, Emergency, false}, {"התרעות", 2, Emergency, false}, {"מרחב מוגן", 2, Emergency, false},
	{"ממ ד", 2, Emergency, false}, {"מקלט*", 2, Emergency, false}, {"פיקוד העורף", 1, Emergency, false},
	{"מצב מיוחד", 3, Emergency, false}, {"מצב חירום", 3, Emergency, false}, {"כוננות", 2, Emergency, false},
	{"פונו", 3, Emergency, false}, {"פינוי תושבים", 3, Emergency, false}, {"הורא* פינוי", 4, Emergency, true},
	{"אזהר* פינוי", 4, Emergency, true}, {"להתפנות", 3, Emergency, false}, {"צו* 8", 3, Emergency, false},
	{"גיוס* מילואים", 3, Emergency, false}, {"פליש*", 4, Escalation, false}, {"גרעיני*", 4, Escalation, false},
	{"גרעין", 3, Escalation, false}, {"נשק כימי", 5, Escalation, true}, {"מלחמ*", 1, Escalation, false},
	{"הסלמ*", 2, Escalation, false}, {"הפסק* אש", -3, Calming, false}, {"הפסק* לחימה", -4, Calming, false},
	{"הפוגה", -3, Calming, false}, {"הפוגות", -3, Calming, false}, {"רגיעה", -2, Calming, false},
	{"הסכ* שלום", -3, Calming, false}, {"משא ומתן", -1, Calming, false}, {"מו מ", -1, Calming, false},
	{"נסיג*", -1, Calming, false}, {"חזרה שגרה", -2, Calming, false}, {"אזעק* שווא", -3, Calming, false},
	{"סיום מלחמה", -3, Calming, false}, {"פליטים", 1, Humanitarian, false}, {"עקורים", 2, Humanitarian, false},
	{"מפונים", 2, Humanitarian, false}, {"רעב", 2, Humanitarian, false}, {"הרעבה", 3, Humanitarian, false},
	{"הומניטרי*", 1, Humanitarian, false}, {"תת תזונה", 2, Humanitarian, false},
}

var arabic = []termDef{
	{"غارة", 4, Attack, true}, {"غارات", 4, Attack, true}, {"ضرب* جوي*", 4, Attack, true},
	{"ضربات", 2, Attack, false}, {"صاروخ*", 3, Attack, false}, {"صواريخ", 3, Attack, false},
	{"هجوم* صاروخي*", 2, Attack, true}, {"باليستي*", 3, Attack, true}, {"قذائف", 3, Attack, false},
	{"مسيرة", 3, Attack, false}, {"مسيرات*", 3, Attack, false}, {"قصف*", 3, Attack, false},
	{"يقصف*", 3, Attack, false}, {"تقصف*", 3, Attack, false}, {"انفجار*", 3, Attack, false},
	{"تفجير*", 3, Attack, false}, {"متفجر*", 2, Attack, false}, {"هجوم", 2, Attack, false},
	{"هجوما*", 2, Attack, false}, {"هجمات", 2, Attack, false}, {"يهاجمون", 2, Attack, false},
	{"استهد*", 2, Attack, false}, {"تستهدف", 2, Attack, false}, {"يستهدف", 2, Attack, false},
	{"اعتداء*", 2, Attack, false}, {"اشتباك*", 2, Fighting, false}, {"معارك", 2, Fighting, false},
	{"قتال*", 2, Fighting, false}, {"اقتح*", 2, Fighting, false}, {"يقتحم*", 2, Fighting, false},
	{"تقتحم*", 2, Fighting, false}, {"توغل*", 3, Fighting, false}, {"اجتياح*", 3, Fighting, false},
	{"عملي* عسكري*", 2, Fighting, false}, {"حصار*", 3, Fighting, false}, {"محاصر*", 3, Fighting, false},
	{"تحاصر*", 3, Fighting, false}, {"رصاص*", 2, Fighting, false}, {"مسلحين", 2, Fighting, false},
	{"قوات", 1, Fighting, false}, {"احتلال*", 1, Fighting, false}, {"مستوطن*", 1, Fighting, false},
	{"قتل*", 3, Casualties, false}, {"قتيل*", 3, Casualties, false}, {"مقتل*", 3, Casualties, false},
	{"يقتل", 3, Casualties, false}, {"تقتل", 3, Casualties, false}, {"شهيد*", 3, Casualties, false},
	{"شهداء", 3, Casualties, false}, {"استشه*", 3, Casualties, false}, {"مصرع", 3, Casualties, false},
	{"اغتيال*", 3, Casualties, false}, {"وفاة", 2, Casualties, false}, {"جثث", 2, Casualties, false},
	{"جرحى", 2, Casualties, false}, {"جريح*", 2, Casualties, false}, {"مصابين", 2, Casualties, false},
	{"ضحايا", 3, Casualties, false}, {"مجزر*", 4, Casualties, true}, {"مقبر* جماعي*", 3, Casualties, false},
	{"رهائن", 3, Casualties, false}, {"كهرباء", 1, Infrastructure, false}, {"انقطاع* كهرباء", 2, Infrastructure, false},
	{"انقطاع* تيار", 3, Infrastructure, false}, {"انقطاع* إنترنت", 3, Infrastructure, false}, {"انقطاع* مياه", 2, Infrastructure, false},
	{"محط* كهرباء", 2, Infrastructure, false}, {"مستشف*", 2, Infrastructure, false}, {"إخلاء*", 3, Emergency, false},
	{"إجلاء*", 3, Emergency, false}, {"أوامر إخلاء", 2, Emergency, true}, {"حظر* تجو*", 3, Emergency, false},
	{"أحكام عرفية", 4, Emergency, true}, {"حالة طوارئ", 3, Emergency, false}, {"استنفار*", 2, Emergency, false},
	{"تعبئة عامة", 3, Emergency, false}, {"صفار* إنذار", 3, Emergency, false}, {"صافر* إنذار", 3, Emergency, false},
	{"غزو*", 4, Escalation, true}, {"نووي*", 4, Escalation, false}, {"أسلحة كيم*", 5, Escalation, true},
	{"سلاح* كيم*", 5, Escalation, true}, {"إعلان حرب*", 5, Escalation, true}, {"تصعيد*", 2, Escalation, false},
	{"وقف* إطلاق* نار", -3, Calming, false}, {"وقف* نار", -3, Calming, false}, {"هدن*", -3, Calming, false},
	{"تهدئة", -3, Calming, false}, {"خفض* تصعيد*", -3, Calming, false}, {"وقف* حرب*", -3, Calming, false},
	{"إنهاء* حرب*", -3, Calming, false}, {"وقف* قتال*", -3, Calming, false}, {"محادثات سلام", -2, Calming, false},
	{"اتفاق* سلام", -3, Calming, false}, {"مفاوض*", -1, Calming, false}, {"تبادل* أسرى", -1, Calming, false},
	{"انسحاب*", -1, Calming, false}, {"لاجئ*", 1, Humanitarian, false}, {"نزوح*", 2, Humanitarian, false},
	{"نازح*", 2, Humanitarian, false}, {"تهجير*", 2, Humanitarian, false}, {"مجاع*", 3, Humanitarian, false},
	{"تجويع*", 3, Humanitarian, false}, {"جوع*", 2, Humanitarian, false}, {"سوء تغذية", 2, Humanitarian, false},
	{"إنساني*", 1, Humanitarian, false}, {"مساعدات", 1, Humanitarian, false}, {"نقص", 1, Humanitarian, false},
	{"كوليرا", 2, Humanitarian, false}, {"مخيم*", 1, Humanitarian, false},
}
