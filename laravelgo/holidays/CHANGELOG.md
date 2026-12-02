# Changelog

## v0.1.0 - Initial release

- Laravel Go package: `HOLIDAYS_COUNTRY`, `HOLIDAYS_REGION`, `HOLIDAYS_WEEKEND` and `HOLIDAYS_LOCALE` build a calendar, registered as a service; `From(ctx)` returns it.
- Validation rules `BusinessDay` and `NotHoliday`.
- View functions `isHoliday`, `isBusinessDay` and `holidayName`.
- Console command `holidays:list [year] --country= --region=`.
- Core types, countries, kinds and errors re-exported.
