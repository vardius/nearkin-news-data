package news

import (
	"slices"
	"strings"
)

// What Arabic and Hebrew text needs before it is matched.
//
// Both write short words onto the front of the next one: "and", "in", "to", "the" ("وبالصواريخ"
// is "and with the missiles", "בעזה" is "in Gaza"). Word lists and place names are written without
// them, and a word is looked up as itself and as each shorter form.
//
// Both also spell one word several ways: Arabic with or without its vowel marks, and with أ, إ or ا,
// ة or ه, ى or ي at the ends; Hebrew with or without its points. normalizeScripts writes each word
// one way, the same for the text, the word lists and the gazetteer.

// arabicConjunctions, then arabicPrepositions, then the article, as they stack.
var (
	arabicConjunctions = []string{"و", "ف"}
	arabicPrepositions = []string{"ب", "ل", "ك"}
)

// minRest is the fewest letters a word keeps once a prefix is taken off.
const minRest = 2

// forms is a word and the words it may be once its prefixes are taken off, itself first.
func forms(word, lang string) []string {
	switch lang {
	case "ar":
		return arabicForms(word)
	case "he":
		return hebrewForms(word)
	}
	return []string{word}
}

func arabicForms(word string) []string {
	out := []string{word}
	add := func(s string) {
		if runeCount(s) >= minRest && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	stems := []string{word}
	for _, c := range arabicConjunctions {
		if rest, ok := strings.CutPrefix(word, c); ok && runeCount(rest) > minRest {
			stems = append(stems, rest)
		}
	}
	for _, s := range stems {
		add(s)
		// "لل" is ل with the article, its alif dropped: "للصواريخ" is "to the missiles".
		if rest, ok := strings.CutPrefix(s, "لل"); ok && runeCount(rest) > minRest {
			add(rest)
			add("ال" + rest)
		}
		for _, p := range arabicPrepositions {
			if rest, ok := strings.CutPrefix(s, p); ok && runeCount(rest) > minRest {
				add(rest)
				if bare, ok := strings.CutPrefix(rest, "ال"); ok {
					add(bare)
				}
			}
		}
		if bare, ok := strings.CutPrefix(s, "ال"); ok {
			add(bare)
		}
	}
	return out
}

// hebrewPrefixChains are the prefixes Hebrew stacks, in the only order it stacks them: ו, then ש or
// כש, then one of ב ל כ מ, then the article ה, which ב ל כ swallow (בבית, not בהבית). Taking them off
// in any other order reads everyday words as others: מלחמה "war" as Hama, בכירי "senior officials of"
// as ירי "gunfire".
var hebrewPrefixChains = func() []string {
	var out []string
	for _, and := range []string{"", "ו"} {
		for _, that := range []string{"", "ש", "כש"} {
			for _, prep := range []string{"", "ב", "ל", "כ", "מ"} {
				for _, the := range []string{"", "ה"} {
					if the == "ה" && (prep == "ב" || prep == "ל" || prep == "כ") {
						continue
					}
					if chain := and + that + prep + the; chain != "" {
						out = append(out, chain)
					}
				}
			}
		}
	}
	return out
}()

// hebrewWhole are words whose first letters look like prefixes but are not: they are only ever
// read as written ("מצור" is a siege, not "from Tyre"; "הגדרה" a definition, not Gedera).
var hebrewWhole = map[string]bool{
	"מצור": true, "הגדרה": true, "הוגדרה": true, "מורשה": true, "הורשה": true, "הצפת": true, "החדרה": true,
	"מטיל": true, "מטילים": true, "מטילי": true, "להטיל": true, "התקף": true, "השתקף": true, "משתקף": true,
	"שירי": true, "מירי": true, "בכירי": true, "מכשירי": true,
}

func hebrewForms(word string) []string {
	out := []string{word}
	if hebrewWhole[word] {
		return out
	}
	for _, chain := range hebrewPrefixChains {
		rest, ok := strings.CutPrefix(word, chain)
		if !ok {
			continue
		}
		// A quotation mark after the prefix: מ'היהודים is "from 'the Jews".
		rest = strings.TrimPrefix(rest, "'")
		if runeCount(rest) >= minRest && !slices.Contains(out, rest) {
			out = append(out, rest)
		}
	}
	return out
}

func runeCount(s string) int { return len([]rune(s)) }

// normalizeScripts drops Arabic vowel marks and the stretching tatweel, writes the alef forms as
// ا and the word-final ى and ة as ي and ه, and drops Hebrew points. Hebrew gershayim ״ is written as
// the " the press uses for it, so an acronym splits there the same way whichever it carries (צה"ל
// is צה ל); a geresh inside a word is dropped (ג'נין is גנין), and one elsewhere is a quote mark.
// Russian ё is written е, as most of the press does.
func normalizeScripts(text string) string {
	if !strings.ContainsFunc(text, func(r rune) bool { return r >= 0x0590 && r <= 0x06FF || r == 'ё' || r == 'Ё' }) {
		return text
	}
	rs := []rune(text)
	var b strings.Builder
	for i, r := range rs {
		switch {
		// Geresh inside a Hebrew word marks a sound (ג'נין, Jenin); the gazetteer writes it without.
		case (r == '\'' || r == '׳') && i > 0 && i+1 < len(rs) && isHebrew(rs[i-1]) && isHebrew(rs[i+1]):
			continue
		case r >= 0x064B && r <= 0x065F, r == 0x0670, r == 0x0640:
			continue
		case r >= 0x0591 && r <= 0x05C7 && r != 0x05BE:
			continue
		case r == 'أ', r == 'إ', r == 'آ', r == 'ٱ':
			r = 'ا'
		case r == 'ى':
			r = 'ي'
		case r == 'ة':
			r = 'ه'
		case r == '״':
			r = '"'
		case r == '׳':
			r = '\''
		case r == 'ё':
			r = 'е'
		case r == 'Ё':
			r = 'Е'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// The word tables are written as people spell them and looked up in normalized text.
func init() {
	demonyms = normalizedKeys(demonyms)
	firstNames = normalizedKeys(firstNames)
	notPlaces = normalizedKeys(notPlaces)
	for lang, verbs := range governmentVerbs {
		governmentVerbs[lang] = normalizedKeys(verbs)
	}
}

func normalizedKeys[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[normalizeScripts(k)] = v
	}
	return out
}

func isHebrew(r rune) bool { return r >= 0x05D0 && r <= 0x05EA }
