package browserdetect

import (
	"strconv"
	"strings"
)

// leadingInt reads the leading digits of a version piece, as PHP's (int) cast
// does: "2b8pre" is 2, "x" is 0.
func leadingInt(piece string) int {
	piece = strings.TrimSpace(piece)
	end := 0

	for end < len(piece) && piece[end] >= '0' && piece[end] <= '9' {
		end++
	}

	n, err := strconv.Atoi(piece[:end])
	if err != nil {
		return 0
	}

	return n
}

// humanVersion joins major.minor.patch and drops trailing .0 pieces: 63.0.0 is
// 63, 10.15.7 stays, 0.0.0 is empty. It is the PHP package's trimVersion.
func humanVersion(major, minor, patch int) string {
	joined := strconv.Itoa(major) + "." + strconv.Itoa(minor) + "." + strconv.Itoa(patch)

	switch {
	case joined == "0.0.0":
		joined = ""
	case strings.HasSuffix(joined, ".0.0"):
		joined = strings.TrimSuffix(joined, ".0.0")
	case strings.HasSuffix(joined, ".0"):
		joined = strings.TrimSuffix(joined, ".0")
	}

	return strings.Trim(joined, ".")
}

// compareVersions compares dotted versions piece by piece, numerically. A
// longer version is newer when the shared pieces are equal (11.0 is newer
// than 11), which is what PHP's version_compare does.
func compareVersions(left, right string) int {
	l, r := strings.Split(left, "."), strings.Split(right, ".")

	for i := 0; i < len(l) || i < len(r); i++ {
		switch {
		case i >= len(r):
			return 1
		case i >= len(l):
			return -1
		}

		a, errA := strconv.ParseUint(l[i], 10, 64)
		b, errB := strconv.ParseUint(r[i], 10, 64)

		var order int
		if errA == nil && errB == nil {
			order = cmpUint(a, b)
		} else {
			order = strings.Compare(l[i], r[i])
		}

		if order != 0 {
			return order
		}
	}

	return 0
}

func cmpUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// satisfies applies a comparison operator the way PHP's version_compare
// accepts them. An unknown operator is false.
func satisfies(order int, operator string) bool {
	switch operator {
	case "<", "lt":
		return order < 0
	case "<=", "le":
		return order <= 0
	case ">", "gt":
		return order > 0
	case ">=", "ge":
		return order >= 0
	case "=", "==", "eq":
		return order == 0
	case "!=", "<>", "ne":
		return order != 0
	default:
		return false
	}
}
