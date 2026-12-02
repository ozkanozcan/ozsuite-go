package holidays

import "time"

// Mexico: mandatory rest days of the Ley Federal del Trabajo (article 74), with the Monday rules
// in force since 2006. Days the banking regulator (CNBV) closes banks on (Holy Thursday, Good
// Friday, All Souls' Day and Our Lady of Guadalupe) are bank days.
//
// Federal and local election days, also rest days, are not included.
func mxRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Año Nuevo", whenFixed(time.January, 1)),
		newRule("constitution_day", "Constitution Day", "Día de la Constitución", whenNth(time.February, 1, time.Monday)),
		newRule("benito_juarez_day", "Benito Juárez's Birthday", "Natalicio de Benito Juárez", whenNth(time.March, 3, time.Monday)),
		newRule("maundy_thursday", "Maundy Thursday", "Jueves Santo", whenEaster(-3)).bank(),
		newRule("good_friday", "Good Friday", "Viernes Santo", whenEaster(-2)).bank(),
		newRule("labour_day", "Labour Day", "Día del Trabajo", whenFixed(time.May, 1)),
		newRule("independence_day", "Independence Day", "Día de la Independencia", whenFixed(time.September, 16)),
		newRule("transfer_of_power", "Transfer of Federal Executive Power", "Transmisión del Poder Ejecutivo Federal", whenCustom(transferOfPower)),
		newRule("all_souls_day", "All Souls' Day", "Día de Muertos", whenFixed(time.November, 2)).bank(),
		newRule("revolution_day", "Revolution Day", "Día de la Revolución", whenNth(time.November, 3, time.Monday)),
		newRule("our_lady_of_guadalupe", "Our Lady of Guadalupe", "Día de la Virgen de Guadalupe", whenFixed(time.December, 12)).bank(),
		newRule("christmas_day", "Christmas Day", "Navidad", whenFixed(time.December, 25)),
	}
}

func mxDefinition() definition {
	return national("MX", "Mexico", "México", "es", mxRules())
}

func transferOfPower(year int) (time.Time, bool) {
	// Every six years: 1 October from 2024, 1 December before.
	if year >= 2024 && (year-2024)%6 == 0 {
		return Date(year, time.October, 1), true
	}
	if year <= 2018 && (2018-year)%6 == 0 {
		return Date(year, time.December, 1), true
	}
	return time.Time{}, false
}
