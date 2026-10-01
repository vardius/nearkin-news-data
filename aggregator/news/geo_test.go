package news

import (
	"slices"
	"testing"
)

func placeNames(places []Place) []string {
	var out []string
	for _, p := range places {
		out = append(out, p.Name)
	}
	return out
}

func TestLocate(t *testing.T) {
	g := DefaultGazetteer()
	cases := []struct {
		text, lang string
		hints      []string
		places     []string
		countries  []string
	}{
		// A city with its country in view, or a demonym, is placed.
		{"Israeli drone strike kills Palestinian in Gaza City", "en", nil, []string{"Gaza"}, []string{"PS"}},
		{"Houthis say Saudi strikes on Yemen's Taiz leave dozens of casualties", "en", nil, []string{"Taiz"}, []string{"YE"}},
		{"Russian drones attack cars in Kharkiv Oblast: two killed", "en", nil, []string{"Kharkiv"}, []string{"UA"}},
		// A capital is known by name alone; a country is a country, not its capital.
		{"Missiles fired at Riyadh, intercepted by coalition", "en", nil, []string{"Riyadh"}, []string{"SA"}},
		{"Poland fears the war could spill over", "en", nil, nil, []string{"PL"}},
		// The feed's country decides which of two towns is meant.
		{"Shelling in Pokrovsk overnight", "en", []string{"UA"}, []string{"Pokrovsk"}, []string{"UA"}},
		// Everyday words and people are not places.
		{"Mobile networks fail across the region", "en", nil, nil, nil},
		{"Hamas leader Abbas says talks will resume", "en", []string{"PK"}, nil, nil},
		{"Volodymyr Zelensky meets European leaders", "en", []string{"UA"}, nil, nil},
		{"Сергій Корецький пояснив підвищення ПДВ", "uk", []string{"UA"}, nil, nil},
		// Short capitals only in capitals.
		{"The US and UK sign a deal", "en", nil, nil, []string{"US", "GB"}},
		{"Tell us what you think", "en", nil, nil, nil},
		// Inflected forms.
		{"Росіяни вдарили КАБами по Сумах", "uk", []string{"UA"}, []string{"Sumy"}, []string{"UA"}},
		{"Росіяни вдарили по ринку під Києвом", "uk", []string{"UA"}, []string{"Kyiv"}, []string{"UA"}},
		{"Alarm w Kijowie i we Lwowie", "pl", nil, []string{"Kyiv", "Lviv"}, []string{"UA"}},
		{"Atak na Ukrainę trwał całą noc", "pl", nil, nil, []string{"UA"}},
		// A place is never part of a hyphenated word, and a capital that speaks is its government.
		{"Російський БпЛА атакував житловий район у Новгород-Сіверську", "uk", []string{"UA"}, nil, nil},
		{"Moscow-backed forces shell Donetsk", "en", []string{"UA"}, []string{"Donetsk"}, []string{"UA"}},
		{"Missiles hit Ivano-Frankivsk overnight", "en", []string{"UA"}, []string{"Ivano-Frankivsk"}, []string{"UA"}},
		{"Russian attacks kill eight in Ukraine after Moscow vows to continue war", "en", nil, nil, []string{"UA"}},
		{"Explosions heard in Moscow overnight", "en", nil, []string{"Moscow"}, []string{"RU"}},
		{"Zelenskyy says Moscow terrorising Ukrainians", "en", nil, nil, nil},
		{"Moscow hit by drone attack overnight", "en", nil, []string{"Moscow"}, []string{"RU"}},
		{"Москва заявила про нові удари", "uk", []string{"UA"}, nil, nil},
		// Regions carry coordinates but no country; "Gaza" alone is the Strip.
		{"Explosions reported in Crimea", "en", nil, []string{"Crimea"}, nil},
		{"Israeli strikes kill 20 across Gaza", "en", nil, []string{"Gaza Strip"}, nil},
		// An oblast is placed at its capital, by the name Ukrainian news gives it and declined.
		{"На Київщині за добу через російські удари троє людей загинули", "uk", []string{"UA"}, []string{"Kyiv"}, []string{"UA"}},
		{"Росіяни за добу завдали 712 ударів по Запорізькій області", "uk", []string{"UA"}, []string{"Zaporizhzhya"}, []string{"UA"}},
		{"Удар по Харьковской области", "ru", nil, []string{"Kharkiv"}, []string{"UA"}},
		// Arabic and Hebrew: no capital letters, and prefixes on the names.
		{"غارة إسرائيلية على بيروت", "ar", nil, []string{"Beirut"}, []string{"LB"}},
		{"قصف مدفعي على غزة", "ar", nil, []string{"Gaza Strip"}, nil},
		{"اشتباكات عنيفة في حلب", "ar", nil, []string{"Aleppo"}, []string{"SY"}},
		{"פיצוץ בחיפה", "he", []string{"IL", "PS", "LB"}, []string{"Haifa"}, []string{"IL"}},
		{"אזעקות בתל אביב", "he", []string{"IL", "PS", "LB"}, []string{"Tel Aviv"}, []string{"IL"}},
		{"פשיטה בג'נין", "he", []string{"IL", "PS", "LB"}, []string{"Janīn"}, []string{"PS"}},
		// A capital outweighs a village of its name; its government speaks with the verb first or after.
		{"الحوثيون يطلقون صواريخ على الرياض", "ar", nil, []string{"Riyadh"}, []string{"SA"}},
		{"وقالت موسكو إن الهجوم فشل", "ar", nil, nil, nil},
		// A phrase that holds a place's name is not the place.
		{"البيت الأبيض يدين هجمات الدعم السريع في السودان", "ar", nil, nil, []string{"SD"}},
	}
	for _, c := range cases {
		countries, places := g.Locate(c.text, c.lang, c.hints)
		if !slices.Equal(placeNames(places), c.places) {
			t.Errorf("%q: places %v, want %v", c.text, placeNames(places), c.places)
		}
		if !slices.Equal(countries, c.countries) {
			t.Errorf("%q: countries %v, want %v", c.text, countries, c.countries)
		}
	}
}
