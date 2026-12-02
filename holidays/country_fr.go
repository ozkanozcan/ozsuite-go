package holidays

import "time"

// France: the eleven national holidays of the Code du travail (article L3133-1), plus Good
// Friday and St Stephen's Day in Alsace-Moselle (`AM`, also `57`, `67`, `68`).
//
// Overseas departments' abolition-of-slavery days are not included.
func frRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Jour de l'an", whenFixed(time.January, 1)),
		newRule("good_friday", "Good Friday", "Vendredi saint", whenEaster(-2)).inRegions("AM"),
		newRule("easter_monday", "Easter Monday", "Lundi de Pâques", whenEaster(1)),
		newRule("labour_day", "Labour Day", "Fête du Travail", whenFixed(time.May, 1)),
		newRule("victory_in_europe_day", "Victory in Europe Day", "Victoire 1945", whenFixed(time.May, 8)),
		newRule("ascension_day", "Ascension Day", "Ascension", whenEaster(39)),
		newRule("whit_monday", "Whit Monday", "Lundi de Pentecôte", whenEaster(50)),
		newRule("bastille_day", "Bastille Day", "Fête nationale", whenFixed(time.July, 14)),
		newRule("assumption_day", "Assumption Day", "Assomption", whenFixed(time.August, 15)),
		newRule("all_saints_day", "All Saints' Day", "Toussaint", whenFixed(time.November, 1)),
		newRule("armistice_day", "Armistice Day", "Armistice 1918", whenFixed(time.November, 11)),
		newRule("christmas_day", "Christmas Day", "Noël", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "St. Stephen's Day", "Saint-Étienne", whenFixed(time.December, 26)).inRegions("AM"),
	}
}

func frDefinition() definition {
	def := national("FR", "France", "France", "fr", frRules())
	def.regions = []Region{{
		Code:    "AM",
		Name:    "Alsace-Moselle",
		Aliases: []string{"57", "67", "68", "ALSACE-MOSELLE"},
	}}
	return def
}
