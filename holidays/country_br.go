package holidays

import "time"

// Brazil: national holidays (Laws 662/1949, 6.802/1980, 9.093/1995 and 14.759/2023). Carnival
// and Corpus Christi are optional days for the federal government ("ponto facultativo") but
// banks close, so they are bank days.
func brRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Confraternização Universal", whenFixed(time.January, 1)),
		newRule("carnival_monday", "Carnival Monday", "Segunda-feira de Carnaval", whenEaster(-48)).bank(),
		newRule("carnival_tuesday", "Carnival Tuesday", "Terça-feira de Carnaval", whenEaster(-47)).bank(),
		newRule("good_friday", "Good Friday", "Sexta-feira Santa", whenEaster(-2)),
		newRule("easter_sunday", "Easter Sunday", "Domingo de Páscoa", whenEaster(0)),
		newRule("tiradentes_day", "Tiradentes' Day", "Tiradentes", whenFixed(time.April, 21)),
		newRule("labour_day", "Labour Day", "Dia do Trabalhador", whenFixed(time.May, 1)),
		newRule("corpus_christi", "Corpus Christi", "Corpus Christi", whenEaster(60)).bank(),
		newRule("independence_day", "Independence Day", "Independência do Brasil", whenFixed(time.September, 7)),
		newRule("our_lady_of_aparecida", "Our Lady of Aparecida", "Nossa Senhora Aparecida", whenFixed(time.October, 12)),
		newRule("all_souls_day", "All Souls' Day", "Finados", whenFixed(time.November, 2)),
		newRule("republic_day", "Republic Proclamation Day", "Proclamação da República", whenFixed(time.November, 15)),
		newRule("black_consciousness_day", "National Day of Zumbi and Black Consciousness", "Dia Nacional de Zumbi e da Consciência Negra", whenFixed(time.November, 20)).from(2024),
		newRule("christmas_day", "Christmas Day", "Natal", whenFixed(time.December, 25)),
	}
}

func brDefinition() definition {
	return national("BR", "Brazil", "Brasil", "pt", brRules())
}
