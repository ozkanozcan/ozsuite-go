package holidays

import "time"

// Germany: nationwide holidays plus the holidays of each Land (`BW`, `BY`, ..., `TH`).
//
// Holidays that apply only to some municipalities are not included: Assumption Day in mainly
// Catholic parts of Bavaria, Corpus Christi in parts of Saxony and Thuringia, and the Augsburg
// Peace Festival.
func deRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Neujahr", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Heilige Drei Könige", whenFixed(time.January, 6)).inRegions("BW", "BY", "ST"),
		newRule("womens_day", "International Women's Day", "Internationaler Frauentag", whenFixed(time.March, 8)).inRegions("BE").from(2019),
		newRule("womens_day", "International Women's Day", "Internationaler Frauentag", whenFixed(time.March, 8)).inRegions("MV").from(2023),
		newRule("good_friday", "Good Friday", "Karfreitag", whenEaster(-2)),
		newRule("easter_sunday", "Easter Sunday", "Ostersonntag", whenEaster(0)).inRegions("BB"),
		newRule("easter_monday", "Easter Monday", "Ostermontag", whenEaster(1)),
		newRule("labour_day", "Labour Day", "Tag der Arbeit", whenFixed(time.May, 1)),
		newRule("liberation_day", "Day of Liberation", "Tag der Befreiung", whenDates(Date(2020, time.May, 8), Date(2025, time.May, 8))).inRegions("BE"),
		newRule("ascension_day", "Ascension Day", "Christi Himmelfahrt", whenEaster(39)),
		newRule("whit_sunday", "Whit Sunday", "Pfingstsonntag", whenEaster(49)).inRegions("BB"),
		newRule("whit_monday", "Whit Monday", "Pfingstmontag", whenEaster(50)),
		newRule("corpus_christi", "Corpus Christi", "Fronleichnam", whenEaster(60)).inRegions("BW", "BY", "HE", "NW", "RP", "SL"),
		newRule("assumption_day", "Assumption Day", "Mariä Himmelfahrt", whenFixed(time.August, 15)).inRegions("SL"),
		newRule("world_childrens_day", "World Children's Day", "Weltkindertag", whenFixed(time.September, 20)).inRegions("TH").from(2019),
		newRule("german_unity_day", "Day of German Unity", "Tag der Deutschen Einheit", whenFixed(time.October, 3)),
		newRule("reformation_day", "Reformation Day", "Reformationstag", whenFixed(time.October, 31)).inRegions("BB", "MV", "SN", "ST", "TH"),
		newRule("reformation_day", "Reformation Day", "Reformationstag", whenFixed(time.October, 31)).inRegions("HB", "HH", "NI", "SH").from(2018),
		newRule("reformation_day", "Reformation Day", "Reformationstag", whenDates(Date(2017, time.October, 31))),
		newRule("all_saints_day", "All Saints' Day", "Allerheiligen", whenFixed(time.November, 1)).inRegions("BW", "BY", "NW", "RP", "SL"),
		newRule("repentance_and_prayer_day", "Repentance and Prayer Day", "Buß- und Bettag", whenOnOrAfter(time.November, 16, time.Wednesday)).inRegions("SN"),
		newRule("christmas_day", "Christmas Day", "1. Weihnachtstag", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "St. Stephen's Day", "2. Weihnachtstag", whenFixed(time.December, 26)),
	}
}

func deDefinition() definition {
	def := national("DE", "Germany", "Deutschland", "de", deRules())
	def.regions = []Region{
		{Code: "BW", Name: "Baden-Württemberg"},
		{Code: "BY", Name: "Bavaria"},
		{Code: "BE", Name: "Berlin"},
		{Code: "BB", Name: "Brandenburg"},
		{Code: "HB", Name: "Bremen"},
		{Code: "HH", Name: "Hamburg"},
		{Code: "HE", Name: "Hesse"},
		{Code: "MV", Name: "Mecklenburg-Western Pomerania"},
		{Code: "NI", Name: "Lower Saxony"},
		{Code: "NW", Name: "North Rhine-Westphalia"},
		{Code: "RP", Name: "Rhineland-Palatinate"},
		{Code: "SL", Name: "Saarland"},
		{Code: "SN", Name: "Saxony"},
		{Code: "ST", Name: "Saxony-Anhalt"},
		{Code: "SH", Name: "Schleswig-Holstein"},
		{Code: "TH", Name: "Thuringia"},
	}
	return def
}
