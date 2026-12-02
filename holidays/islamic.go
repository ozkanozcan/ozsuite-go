package holidays

import "time"

// Feast is an Islamic feast whose first day is taken from a published table.
//
// The Islamic calendar is lunar and its months start with the sighting or the
// calculated visibility of the new crescent, which each authority decides on
// its own. A computed approximation can be a day off, so countries that need
// these feasts use the dates their authority publishes, embedded for a bounded
// range of years. Asking for a year outside the range is an error matching
// ErrYearOutOfRange.
type Feast uint8

// Feasts.
const (
	// EidAlFitr is Ramazan Bayrami, 1 Shawwal.
	EidAlFitr Feast = iota + 1
	// EidAlAdha is Kurban Bayrami, 10 Dhu al-Hijjah.
	EidAlAdha
)

// FeastDate is the first day of one feast.
type FeastDate struct {
	// Feast is the feast.
	Feast Feast
	// Date is its first day.
	Date time.Time
}

// FeastTable is a published table of feast first days.
type FeastTable struct {
	// Source says who publishes the dates.
	Source string
	// MinYear is the first Gregorian year the table covers completely.
	MinYear int
	// MaxYear is the last Gregorian year the table covers completely.
	MaxYear int
	// Dates holds the first day of each feast, in date order.
	Dates []FeastDate
}

// FirstDays returns the first days of feast in the table, in date order. A
// Gregorian year may hold two (Eid al-Fitr falls twice in 2033).
func (t FeastTable) FirstDays(feast Feast) []time.Time {
	var days []time.Time
	for _, d := range t.Dates {
		if d.Feast == feast {
			days = append(days, d.Date)
		}
	}
	return days
}

// Diyanet returns Turkiye's table: first days of Ramazan Bayrami and Kurban
// Bayrami as published by the Presidency of Religious Affairs (Diyanet Isleri
// Baskanligi), for 2020 to 2035.
//
// 2022 to 2035 are taken from Diyanet's "Resmi Tatiller" pages
// (https://vakithesaplama.diyanet.gov.tr/, one page per year). 2020 and 2021
// are past dates as observed in Turkiye. The table is built on every call, so
// callers may keep or change the result freely.
func Diyanet() FeastTable {
	f := func(feast Feast, y int, m time.Month, d int) FeastDate {
		return FeastDate{Feast: feast, Date: Date(y, m, d)}
	}
	const (
		fitr = EidAlFitr
		adha = EidAlAdha
	)
	return FeastTable{
		Source:  "Diyanet İşleri Başkanlığı (vakithesaplama.diyanet.gov.tr)",
		MinYear: 2020,
		MaxYear: 2035,
		Dates: []FeastDate{
			f(fitr, 2020, 5, 24), f(adha, 2020, 7, 31),
			f(fitr, 2021, 5, 13), f(adha, 2021, 7, 20),
			f(fitr, 2022, 5, 2), f(adha, 2022, 7, 9),
			f(fitr, 2023, 4, 21), f(adha, 2023, 6, 28),
			f(fitr, 2024, 4, 10), f(adha, 2024, 6, 16),
			f(fitr, 2025, 3, 30), f(adha, 2025, 6, 6),
			f(fitr, 2026, 3, 20), f(adha, 2026, 5, 27),
			f(fitr, 2027, 3, 9), f(adha, 2027, 5, 16),
			f(fitr, 2028, 2, 26), f(adha, 2028, 5, 5),
			f(fitr, 2029, 2, 14), f(adha, 2029, 4, 24),
			f(fitr, 2030, 2, 4), f(adha, 2030, 4, 13),
			f(fitr, 2031, 1, 24), f(adha, 2031, 4, 2),
			f(fitr, 2032, 1, 14), f(adha, 2032, 3, 22),
			f(fitr, 2033, 1, 2), f(adha, 2033, 3, 11),
			f(fitr, 2033, 12, 23), f(adha, 2034, 3, 1),
			f(fitr, 2034, 12, 12), f(adha, 2035, 2, 18),
			f(fitr, 2035, 12, 1),
		},
	}
}
