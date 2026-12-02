package holidays

import "time"

// Türkiye: Law No. 2429 on National Holidays and General Days Off (as amended by Law No. 6752),
// with Ramazan Bayramı and Kurban Bayramı from the Diyanet table.
//
// The afternoons of 28 October and of each feast's eve (*arife*) are official half days.
func trRules() []rule {
	t := Diyanet()
	return []rule{
		newRule("new_years_day", "New Year's Day", "Yılbaşı", whenFixed(time.January, 1)),
		newRule("ramazan_bayrami_arife", "Eve of Ramadan Feast", "Ramazan Bayramı Arifesi", whenIslamic(t, EidAlFitr, -1)).halfDay(),
		newRule("ramazan_bayrami_1", "Ramadan Feast Day 1", "Ramazan Bayramı 1. Gün", whenIslamic(t, EidAlFitr, 0)),
		newRule("ramazan_bayrami_2", "Ramadan Feast Day 2", "Ramazan Bayramı 2. Gün", whenIslamic(t, EidAlFitr, 1)),
		newRule("ramazan_bayrami_3", "Ramadan Feast Day 3", "Ramazan Bayramı 3. Gün", whenIslamic(t, EidAlFitr, 2)),
		newRule("national_sovereignty_and_childrens_day", "National Sovereignty and Children's Day", "Ulusal Egemenlik ve Çocuk Bayramı", whenFixed(time.April, 23)),
		newRule("labour_day", "Labour and Solidarity Day", "Emek ve Dayanışma Günü", whenFixed(time.May, 1)),
		newRule("youth_and_sports_day", "Commemoration of Atatürk, Youth and Sports Day", "Atatürk'ü Anma, Gençlik ve Spor Bayramı", whenFixed(time.May, 19)),
		newRule("kurban_bayrami_arife", "Eve of Sacrifice Feast", "Kurban Bayramı Arifesi", whenIslamic(t, EidAlAdha, -1)).halfDay(),
		newRule("kurban_bayrami_1", "Sacrifice Feast Day 1", "Kurban Bayramı 1. Gün", whenIslamic(t, EidAlAdha, 0)),
		newRule("kurban_bayrami_2", "Sacrifice Feast Day 2", "Kurban Bayramı 2. Gün", whenIslamic(t, EidAlAdha, 1)),
		newRule("kurban_bayrami_3", "Sacrifice Feast Day 3", "Kurban Bayramı 3. Gün", whenIslamic(t, EidAlAdha, 2)),
		newRule("kurban_bayrami_4", "Sacrifice Feast Day 4", "Kurban Bayramı 4. Gün", whenIslamic(t, EidAlAdha, 3)),
		newRule("democracy_and_national_unity_day", "Democracy and National Unity Day", "Demokrasi ve Millî Birlik Günü", whenFixed(time.July, 15)).from(2017),
		newRule("victory_day", "Victory Day", "Zafer Bayramı", whenFixed(time.August, 30)),
		newRule("republic_day_eve", "Republic Day Eve", "Cumhuriyet Bayramı Arifesi", whenFixed(time.October, 28)).halfDay(),
		newRule("republic_day", "Republic Day", "Cumhuriyet Bayramı", whenFixed(time.October, 29)),
	}
}

func trDefinition() definition {
	def := national("TR", "Türkiye", "Türkiye", "tr", trRules())
	def.minYear, def.maxYear = 2020, 2035
	return def
}
