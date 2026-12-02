# Changelog

## v0.1.0 - Initial release

- Calendar with holidays for a year, between two dates, on a date, next holiday and holiday name lookup.
- 26 countries with one rule engine: fixed dates, nth weekdays, Western and Orthodox Easter offsets, Islamic feasts from the Diyanet table (Turkiye, 2020 to 2035), weekend observance and substitute days, Japan's substitute and citizens' holidays.
- Regions for Germany (16 Laender), the United Kingdom (ENG, SCT, NIR) and France (Alsace-Moselle).
- Localized names: English and the country's own language, selected with `WithLocale`.
- Business days: `IsBusinessDay`, `NextBusinessDay`, `AddBusinessDays`, `BusinessDaysBetween`, custom weekends.
- Typed errors matching `ErrUnknownCountry`, `ErrUnknownRegion`, `ErrYearOutOfRange` and `ErrInvalidWeekend`.
- `Holiday` JSON encoding.
