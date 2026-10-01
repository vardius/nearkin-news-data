package news

import (
	"slices"
	"testing"
)

func read(lang, text string) Reading {
	return LexiconFor(lang).Read(text)
}

func TestSeverityRisesWithWhatHappened(t *testing.T) {
	calm := read("en", "Chiayi Science Park signals phase III development")
	strike := read("en", "Russian drone strike in Kyiv region kills two people and injures three others")
	missile := read("en", "Missiles fired at Riyadh, intercepted by coalition")
	if calm.Severity != 0 || len(calm.Categories) != 0 {
		t.Fatalf("a business story reads as danger: %+v", calm)
	}
	if strike.Severity < 55 || !strike.Urgent || !slices.Contains(strike.Categories, Casualties) {
		t.Fatalf("a deadly strike reads %+v", strike)
	}
	if missile.Severity < 40 || missile.Severity > strike.Severity {
		t.Fatalf("missiles intercepted %d, a deadly strike %d", missile.Severity, strike.Severity)
	}
}

func TestHedgedReportsReadHalfAndAreNeverUrgent(t *testing.T) {
	sure := read("en", "Air strike hits hospital, killing 12")
	hedged := read("en", "Air strike reportedly hits hospital, killing 12")
	if !hedged.Hedged || hedged.Urgent || hedged.Severity >= sure.Severity {
		t.Fatalf("sure %+v, hedged %+v", sure, hedged)
	}
}

func TestCeasefireLowersTheReading(t *testing.T) {
	fighting := read("en", "Heavy fighting and shelling near the front line")
	truce := read("en", "Ceasefire holds after heavy fighting and shelling near the front line")
	if truce.Severity >= fighting.Severity || !slices.Contains(truce.Categories, Calming) {
		t.Fatalf("fighting %+v, truce %+v", fighting, truce)
	}
}

func TestTermsCountOnceEach(t *testing.T) {
	once := read("en", "Missile hits Kharkiv")
	thrice := read("en", "Missile hits Kharkiv, missile hits Kharkiv, missile hits Kharkiv")
	if once.Severity != thrice.Severity {
		t.Fatalf("repeating a word changed the reading: %d then %d", once.Severity, thrice.Severity)
	}
}

func TestInflectedLanguagesMatchByStem(t *testing.T) {
	uk := read("uk", "Росіяни вдарили КАБами по Сумах: двоє загиблих, є поранені")
	if uk.Severity < 55 || !slices.Contains(uk.Categories, Attack) || !slices.Contains(uk.Categories, Casualties) {
		t.Fatalf("Ukrainian strike reads %+v", uk)
	}
	next := read("uk", "Наступного тижня уряд розгляне бюджет")
	if next.Severity != 0 {
		t.Fatalf(`"next week" reads as an offensive: %+v`, next)
	}
	pl := read("pl", "Nalot rosyjskich dronów na Lwów, są ranni")
	if pl.Severity < 50 || !pl.Urgent {
		t.Fatalf("Polish air raid reads %+v", pl)
	}
}

func TestHeadlineOutweighsItsSummary(t *testing.T) {
	lex := LexiconFor("en")
	briefing := lex.ReadHeadline("Ukraine war briefing: talks continue in Geneva",
		"Missiles and drones were launched overnight; air defences intercepted most, officials said, and several were killed.")
	direct := lex.ReadHeadline("Missiles and drones kill several overnight", "")
	if briefing.Severity >= direct.Severity {
		t.Fatalf("a briefing's summary outweighs a headline: %d vs %d", briefing.Severity, direct.Severity)
	}
}

func TestWordsKeepApostrophesAndSplitHyphens(t *testing.T) {
	got := Words("Air-raid alert in Kharkiv’s centre; зв'язок відновлено")
	want := []string{"air", "raid", "alert", "in", "kharkiv's", "centre", "зв'язок", "відновлено"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
