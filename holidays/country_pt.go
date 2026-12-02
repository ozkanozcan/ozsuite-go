package holidays

import "time"

// Portugal: mandatory public holidays (Código do Trabalho, article 234). Corpus Christi,
// 5 October, 1 November and 1 December were suspended from 2013 to 2015. Carnival is optional and
// listed as an observance.
func ptRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Ano Novo", whenFixed(time.January, 1)),
		newRule("carnival", "Carnival", "Carnaval", whenEaster(-47)).observance(),
		newRule("good_friday", "Good Friday", "Sexta-feira Santa", whenEaster(-2)),
		newRule("easter_sunday", "Easter Sunday", "Domingo de Páscoa", whenEaster(0)),
		newRule("freedom_day", "Freedom Day", "Dia da Liberdade", whenFixed(time.April, 25)),
		newRule("labour_day", "Labour Day", "Dia do Trabalhador", whenFixed(time.May, 1)),
		newRule("corpus_christi", "Corpus Christi", "Corpo de Deus", whenEaster(60)).to(2012),
		newRule("corpus_christi", "Corpus Christi", "Corpo de Deus", whenEaster(60)).from(2016),
		newRule("portugal_day", "Portugal Day", "Dia de Portugal, de Camões e das Comunidades Portuguesas", whenFixed(time.June, 10)),
		newRule("assumption_day", "Assumption Day", "Assunção de Nossa Senhora", whenFixed(time.August, 15)),
		newRule("republic_day", "Republic Day", "Implantação da República", whenFixed(time.October, 5)).to(2012),
		newRule("republic_day", "Republic Day", "Implantação da República", whenFixed(time.October, 5)).from(2016),
		newRule("all_saints_day", "All Saints' Day", "Dia de Todos-os-Santos", whenFixed(time.November, 1)).to(2012),
		newRule("all_saints_day", "All Saints' Day", "Dia de Todos-os-Santos", whenFixed(time.November, 1)).from(2016),
		newRule("restoration_of_independence", "Restoration of Independence", "Restauração da Independência", whenFixed(time.December, 1)).to(2012),
		newRule("restoration_of_independence", "Restoration of Independence", "Restauração da Independência", whenFixed(time.December, 1)).from(2016),
		newRule("immaculate_conception", "Immaculate Conception", "Imaculada Conceição", whenFixed(time.December, 8)),
		newRule("christmas_day", "Christmas Day", "Natal", whenFixed(time.December, 25)),
	}
}

func ptDefinition() definition {
	return national("PT", "Portugal", "Portugal", "pt", ptRules())
}
