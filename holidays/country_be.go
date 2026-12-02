package holidays

import "time"

// Belgium: the ten legal public holidays (Royal Decree of 18 April 1974), with Easter Sunday and
// Whit Sunday. Names are in Dutch.
//
// Banking-sector closing days (Good Friday, the day after Ascension, 26 December) and community
// holidays are not included.
func beRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Nieuwjaar", whenFixed(time.January, 1)),
		newRule("easter_sunday", "Easter Sunday", "Pasen", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Paasmaandag", whenEaster(1)),
		newRule("labour_day", "Labour Day", "Dag van de Arbeid", whenFixed(time.May, 1)),
		newRule("ascension_day", "Ascension Day", "Onze-Lieve-Heer-Hemelvaart", whenEaster(39)),
		newRule("whit_sunday", "Whit Sunday", "Pinksteren", whenEaster(49)),
		newRule("whit_monday", "Whit Monday", "Pinkstermaandag", whenEaster(50)),
		newRule("national_day", "Belgian National Day", "Nationale feestdag", whenFixed(time.July, 21)),
		newRule("assumption_day", "Assumption Day", "Onze-Lieve-Vrouw-Hemelvaart", whenFixed(time.August, 15)),
		newRule("all_saints_day", "All Saints' Day", "Allerheiligen", whenFixed(time.November, 1)),
		newRule("armistice_day", "Armistice Day", "Wapenstilstand", whenFixed(time.November, 11)),
		newRule("christmas_day", "Christmas Day", "Kerstmis", whenFixed(time.December, 25)),
	}
}

func beDefinition() definition {
	return national("BE", "Belgium", "België", "nl", beRules())
}
