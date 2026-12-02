package holidays

import "time"

// Spain: the national holidays common to every autonomous community.
//
// Each year the communities add or swap regional days and may move a national holiday that falls
// on a Sunday; those choices are published yearly in the BOE and are not modelled.
func esRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Año Nuevo", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Epifanía del Señor", whenFixed(time.January, 6)),
		newRule("good_friday", "Good Friday", "Viernes Santo", whenEaster(-2)),
		newRule("labour_day", "Labour Day", "Fiesta del Trabajo", whenFixed(time.May, 1)),
		newRule("assumption_day", "Assumption Day", "Asunción de la Virgen", whenFixed(time.August, 15)),
		newRule("national_day", "National Day of Spain", "Fiesta Nacional de España", whenFixed(time.October, 12)),
		newRule("all_saints_day", "All Saints' Day", "Todos los Santos", whenFixed(time.November, 1)),
		newRule("constitution_day", "Constitution Day", "Día de la Constitución Española", whenFixed(time.December, 6)),
		newRule("immaculate_conception", "Immaculate Conception", "Inmaculada Concepción", whenFixed(time.December, 8)),
		newRule("christmas_day", "Christmas Day", "Natividad del Señor", whenFixed(time.December, 25)),
	}
}

func esDefinition() definition {
	return national("ES", "Spain", "España", "es", esRules())
}
