package revisionable

import (
	"fmt"
	"strconv"
	"strings"
)

// phpTime is a calendar date and wall-clock time with a UTC offset.
type phpTime struct {
	year, month, day            int
	hour, minute, second, micro int
	offset                      int // seconds from UTC
}

var (
	daysShort  = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	daysLong   = [7]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	monthsLong = [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
)

func isLeap(y int) bool { return (y%4 == 0 && y%100 != 0) || y%400 == 0 }

func daysInMonth(y, m int) int {
	switch m {
	case 2:
		if isLeap(y) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// daysFromCivil returns the days since 1970-01-01 (proleptic Gregorian).
func daysFromCivil(y, m, d int) int {
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	shifted := m - 3
	if m <= 2 {
		shifted = m + 9
	}
	doy := (153*shifted+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func digits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// parsePHPTime parses "Y-m-d", "Y-m-d H:i:s", the same with a T, fractional
// seconds and a Z or +hh:mm offset. The wall clock is kept as written.
func parsePHPTime(value string) (phpTime, bool) {
	value = strings.TrimSpace(value)
	date, rest, hasTime := value, "", false
	if i := strings.IndexAny(value, " T"); i >= 0 {
		date, rest, hasTime = value[:i], strings.TrimSpace(value[i+1:]), true
	}
	parts := strings.SplitN(date, "-", 3)
	if len(parts) != 3 {
		return phpTime{}, false
	}
	y, err := strconv.Atoi(parts[0])
	if err != nil {
		return phpTime{}, false
	}
	m, ok1 := digits(parts[1])
	d, ok2 := digits(parts[2])
	if !ok1 || !ok2 || m < 1 || m > 12 || d < 1 || d > daysInMonth(y, m) {
		return phpTime{}, false
	}
	t := phpTime{year: y, month: m, day: d}
	if hasTime && !t.parseClock(rest) {
		return phpTime{}, false
	}
	return t, true
}

func (t *phpTime) parseClock(rest string) bool {
	clock, offset := rest, ""
	if i := strings.IndexAny(rest, "Zz+"); i >= 0 {
		clock, offset = rest[:i], rest[i:]
	} else if i := strings.LastIndex(rest, "-"); i >= 0 {
		clock, offset = rest[:i], rest[i:]
	}
	parts := strings.SplitN(clock, ":", 3)
	var ok bool
	if t.hour, ok = digits(parts[0]); !ok {
		return false
	}
	minute := "0"
	if len(parts) > 1 {
		minute = parts[1]
	}
	if t.minute, ok = digits(minute); !ok {
		return false
	}
	if len(parts) > 2 {
		whole, fraction, _ := strings.Cut(parts[2], ".")
		if t.second, ok = digits(whole); !ok {
			return false
		}
		if fraction != "" {
			if len(fraction) > 6 {
				fraction = fraction[:6]
			}
			fraction += strings.Repeat("0", 6-len(fraction))
			if t.micro, ok = digits(fraction); !ok {
				return false
			}
		}
	}
	if t.hour > 23 || t.minute > 59 || t.second > 59 {
		return false
	}
	switch offset {
	case "", "Z", "z":
		t.offset = 0
	default:
		sign := 1
		if offset[0] == '-' {
			sign = -1
		}
		d := strings.ReplaceAll(offset[1:], ":", "")
		if len(d) != 2 && len(d) != 4 {
			return false
		}
		h, ok1 := digits(d[:2])
		mm := 0
		ok2 := true
		if len(d) == 4 {
			mm, ok2 = digits(d[2:])
		}
		if !ok1 || !ok2 {
			return false
		}
		t.offset = sign * (h*3600 + mm*60)
	}
	return true
}

// weekday returns Monday as 0 and Sunday as 6.
func (t phpTime) weekday() int {
	n := (daysFromCivil(t.year, t.month, t.day) + 3) % 7
	if n < 0 {
		n += 7
	}
	return n
}

func (t phpTime) hour12() int {
	if h := t.hour % 12; h != 0 {
		return h
	}
	return 12
}

func (t phpTime) offsetText(colon bool) string {
	sign := '+'
	if t.offset < 0 {
		sign = '-'
	}
	minutes := t.offset
	if minutes < 0 {
		minutes = -minutes
	}
	minutes /= 60
	sep := ""
	if colon {
		sep = ":"
	}
	return fmt.Sprintf("%c%02d%s%02d", sign, minutes/60, sep, minutes%60)
}

func (t phpTime) ordinal() string {
	switch {
	case t.day >= 11 && t.day <= 13:
		return "th"
	case t.day%10 == 1:
		return "st"
	case t.day%10 == 2:
		return "nd"
	case t.day%10 == 3:
		return "rd"
	}
	return "th"
}

// format formats like PHP's DateTime::format for the supported symbols:
// d D j l N S w z F m M n t L Y y a A g G h H i s u v e T P p O Z c r U.
// A backslash escapes the next character.
func (t phpTime) format(pattern string) string {
	var out strings.Builder
	runes := []rune(pattern)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case '\\':
			if i+1 < len(runes) {
				i++
				out.WriteRune(runes[i])
			}
		case 'd':
			fmt.Fprintf(&out, "%02d", t.day)
		case 'D':
			out.WriteString(daysShort[t.weekday()])
		case 'j':
			out.WriteString(strconv.Itoa(t.day))
		case 'l':
			out.WriteString(daysLong[t.weekday()])
		case 'N':
			out.WriteString(strconv.Itoa(t.weekday() + 1))
		case 'S':
			out.WriteString(t.ordinal())
		case 'w':
			out.WriteString(strconv.Itoa((t.weekday() + 1) % 7))
		case 'z':
			out.WriteString(strconv.Itoa(daysFromCivil(t.year, t.month, t.day) - daysFromCivil(t.year, 1, 1)))
		case 'F':
			out.WriteString(monthsLong[t.month-1])
		case 'm':
			fmt.Fprintf(&out, "%02d", t.month)
		case 'M':
			out.WriteString(monthsLong[t.month-1][:3])
		case 'n':
			out.WriteString(strconv.Itoa(t.month))
		case 't':
			out.WriteString(strconv.Itoa(daysInMonth(t.year, t.month)))
		case 'L':
			if isLeap(t.year) {
				out.WriteByte('1')
			} else {
				out.WriteByte('0')
			}
		case 'Y':
			out.WriteString(strconv.Itoa(t.year))
		case 'y':
			fmt.Fprintf(&out, "%02d", ((t.year%100)+100)%100)
		case 'a':
			if t.hour < 12 {
				out.WriteString("am")
			} else {
				out.WriteString("pm")
			}
		case 'A':
			if t.hour < 12 {
				out.WriteString("AM")
			} else {
				out.WriteString("PM")
			}
		case 'g':
			out.WriteString(strconv.Itoa(t.hour12()))
		case 'G':
			out.WriteString(strconv.Itoa(t.hour))
		case 'h':
			fmt.Fprintf(&out, "%02d", t.hour12())
		case 'H':
			fmt.Fprintf(&out, "%02d", t.hour)
		case 'i':
			fmt.Fprintf(&out, "%02d", t.minute)
		case 's':
			fmt.Fprintf(&out, "%02d", t.second)
		case 'u':
			fmt.Fprintf(&out, "%06d", t.micro)
		case 'v':
			fmt.Fprintf(&out, "%03d", t.micro/1000)
		case 'e', 'T':
			if t.offset == 0 {
				out.WriteString("UTC")
			} else {
				out.WriteString(t.offsetText(true))
			}
		case 'p':
			if t.offset == 0 {
				out.WriteByte('Z')
			} else {
				out.WriteString(t.offsetText(true))
			}
		case 'P':
			out.WriteString(t.offsetText(true))
		case 'O':
			out.WriteString(t.offsetText(false))
		case 'Z':
			out.WriteString(strconv.Itoa(t.offset))
		case 'c':
			out.WriteString(t.format("Y-m-d\\TH:i:sP"))
		case 'r':
			out.WriteString(t.format("D, d M Y H:i:s O"))
		case 'U':
			unix := daysFromCivil(t.year, t.month, t.day)*86400 + t.hour*3600 + t.minute*60 + t.second - t.offset
			out.WriteString(strconv.Itoa(unix))
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}
