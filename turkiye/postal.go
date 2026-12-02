package turkiye

import (
	"fmt"
	"strings"
)

// IsValidPostalCode reports whether code is shaped like a Turkish postal code:
// exactly five ASCII digits whose first two are the plate code of a province
// (01 to 81). Surrounding spaces are not allowed. It checks structure only; it
// does not tell whether the code is assigned.
func IsValidPostalCode(code string) bool {
	_, ok := postalPlate(code)
	return ok
}

func postalPlate(code string) (int, bool) {
	if len(code) != 5 || !allDigits(code) {
		return 0, false
	}
	plate := int(code[0]-'0')*10 + int(code[1]-'0')
	return plate, plate >= 1 && plate <= 81
}

// PostalCodeProvince returns the province a postal code belongs to by its first
// two digits. It returns ErrInvalidPostalCode when the code is malformed.
func (d *Dataset) PostalCodeProvince(code string) (Province, error) {
	plate, ok := postalPlate(code)
	if !ok {
		return Province{}, ErrInvalidPostalCode
	}
	return d.Province(plate)
}

// PostalCodeMatchesProvince reports whether the code's first two digits are the
// plate code of the province, given by name or plate code ("Ankara", "06",
// "6"). It is false when the code is malformed or the province unknown.
func (d *Dataset) PostalCodeMatchesProvince(code, province string) bool {
	fromCode, err := d.PostalCodeProvince(code)
	if err != nil {
		return false
	}
	given, err := d.FindProvince(province)
	return err == nil && given.ID == fromCode.ID
}

// DistrictInProvince reports whether the province (name or plate code) has a
// district of this name, ignoring case and accents.
func (d *Dataset) DistrictInProvince(province, district string) bool {
	p, err := d.FindProvince(province)
	if err != nil {
		return false
	}
	_, err = d.FindDistrict(p.ID, district)
	return err == nil
}

// NormalizePostalCode normalizes a postal code cell as found in spreadsheets:
// digits only, left-padded with zeros to five digits (01100 may have been
// stored as the number 1100, or as "1100.0"). It returns ErrInvalidPostalCode
// when the cell is empty, holds other characters or has more than five digits.
// It does not check the plate code prefix; use IsValidPostalCode for that.
func NormalizePostalCode(cell string) (string, error) {
	cell = strings.TrimSuffix(strings.TrimSpace(cell), ".0")
	if cell == "" || len(cell) > 5 || !allDigits(cell) {
		return "", ErrInvalidPostalCode
	}
	return fmt.Sprintf("%05s", cell), nil
}

// SourceDateFromName extracts the date in a file name such as
// "pk_20241031.xlsx" (YYYYMMDD, not part of a longer digit run) as YYYY-MM-DD.
// ok is false when there is none.
func SourceDateFromName(name string) (date string, ok bool) {
	for i := 0; i+8 <= len(name); i++ {
		w := name[i : i+8]
		if !allDigits(w) || (i > 0 && isDigit(name[i-1])) || (i+8 < len(name) && isDigit(name[i+8])) {
			continue
		}
		y, m, d := atoi(w[0:4]), atoi(w[4:6]), atoi(w[6:8])
		if y >= 2000 && y <= 2100 && m >= 1 && m <= 12 && d >= 1 && d <= 31 {
			return fmt.Sprintf("%04d-%02d-%02d", y, m, d), true
		}
	}
	return "", false
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func atoi(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}
