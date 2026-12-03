package barcode

import (
	"fmt"
	"strings"
)

// Type is a barcode type. Values are the short names used by milon/barcode
// (C128, EAN13, I25, QRCODE, ...), so they can be stored, sent as JSON and
// read from the environment as they are.
type Type string

// 1D barcode types.
const (
	// Code128 is Code 128 with automatic character set selection (C128). It
	// accepts ASCII 0 to 127, up to 80 characters.
	Code128 Type = "C128"
	// Code128A is Code 128 set A (C128A): digits, capitals, punctuation and
	// control characters. The data is validated against the set.
	Code128A Type = "C128A"
	// Code128B is Code 128 set B (C128B): printable ASCII including lowercase.
	Code128B Type = "C128B"
	// Code128C is Code 128 set C (C128C): an even number of digits.
	Code128C Type = "C128C"
	// Code39 is Code 39 (C39): 0-9 A-Z - . space $ / + %, lowercase is
	// uppercased.
	Code39 Type = "C39"
	// Code39Checksum is Code 39 with a modulo 43 check character (C39+).
	Code39Checksum Type = "C39+"
	// Code39Ext is Code 39 Extended, which encodes all of ASCII (C39E).
	Code39Ext Type = "C39E"
	// Code39ExtChecksum is Code 39 Extended with a check character (C39E+).
	Code39ExtChecksum Type = "C39E+"
	// Code93 is Code 93 with its two check characters (C93).
	Code93 Type = "C93"
	// Code93Ext is Code 93 Extended, which encodes all of ASCII (C93E). It is
	// not part of milon/barcode.
	Code93Ext Type = "C93E"
	// EAN13 is EAN-13: 12 digits, or 13 with the check digit.
	EAN13 Type = "EAN13"
	// EAN8 is EAN-8: 7 digits, or 8 with the check digit.
	EAN8 Type = "EAN8"
	// UPCA is UPC-A: 11 digits, or 12 with the check digit.
	UPCA Type = "UPCA"
	// ITF is Interleaved 2 of 5 (I25): an even number of digits.
	ITF Type = "I25"
	// ITFChecksum is Interleaved 2 of 5 with a check digit appended (I25+): an
	// odd number of digits.
	ITFChecksum Type = "I25+"
	// Standard2of5 is Standard (industrial) 2 of 5 (S25): digits.
	Standard2of5 Type = "S25"
	// Standard2of5Checksum is Standard 2 of 5 with a check digit appended (S25+).
	Standard2of5Checksum Type = "S25+"
	// Codabar is Codabar (CODABAR): 0-9 - $ : / . + between a start and a stop
	// character A to D; A is used for both when they are missing.
	Codabar Type = "CODABAR"
	// EAN2 is the two digit EAN/UPC supplement (EAN2), printed next to an
	// EAN-13 or UPC-A on magazines and books.
	EAN2 Type = "EAN2"
	// EAN5 is the five digit EAN/UPC supplement (EAN5), such as the price
	// of a book.
	EAN5 Type = "EAN5"
	// UPCE is UPC-E, the short form of UPC-A (UPCE): 6, 7 or 8 digits, or the
	// 11 or 12 digits of a UPC-A that can be shortened.
	UPCE Type = "UPCE"
	// MSI is MSI Plessey without a check digit (MSI): digits.
	MSI Type = "MSI"
	// MSIChecksum is MSI Plessey with a modulo 11 check digit appended (MSI+).
	MSIChecksum Type = "MSI+"
	// Code11 is Code 11 (CODE11): digits and "-", with its check characters.
	Code11 Type = "CODE11"
	// Pharmacode is the one-track Pharmacode of the pharmaceutical industry
	// (PHARMA): an integer from 3 to 131070.
	Pharmacode Type = "PHARMA"
	// Pharmacode2Track is the two-track Pharmacode (PHARMA2T): an integer from 4
	// to 64570080, drawn with bars of different heights.
	Pharmacode2Track Type = "PHARMA2T"
	// GS1128 is GS1-128 (GS1-128): Code 128 with FNC1 carrying GS1 Application
	// Identifiers, written like (01)09501101530003(17)140704.
	GS1128 Type = "GS1-128"
)

// Postal types. They are drawn with bars of different heights.
const (
	// Postnet is the USPS POSTNET code (POSTNET): digits, a check digit is
	// added.
	Postnet Type = "POSTNET"
	// Planet is the USPS PLANET code (PLANET): digits, a check digit is added.
	Planet Type = "PLANET"
	// RMS4CC is the Royal Mail 4-State Customer Code (RMS4CC): 0-9 A-Z, a check
	// character is added.
	RMS4CC Type = "RMS4CC"
	// KIX is the Dutch KIX code (KIX): the Royal Mail four-state alphabet
	// without start, stop and check character.
	KIX Type = "KIX"
	// IMB is the USPS Intelligent Mail barcode (IMB): a 20 digit tracking code
	// and an optional 5, 9 or 11 digit routing code after a "-".
	IMB Type = "IMB"
)

// 2D barcode types.
const (
	// QR is a QR Code (QRCODE).
	QR Type = "QRCODE"
	// DataMatrix is a Data Matrix code (DATAMATRIX).
	DataMatrix Type = "DATAMATRIX"
	// PDF417 is a PDF417 stacked code (PDF417).
	PDF417 Type = "PDF417"
	// Aztec is an Aztec code (AZTEC). It is not part of milon/barcode.
	Aztec Type = "AZTEC"
)

// Types returns every supported type, 1D first, in a fresh slice. Useful for
// pickers and exhaustive tests.
func Types() []Type {
	return []Type{
		Code128, Code128A, Code128B, Code128C,
		Code39, Code39Checksum, Code39Ext, Code39ExtChecksum,
		Code93, Code93Ext,
		EAN13, EAN8, UPCA,
		ITF, ITFChecksum, Standard2of5, Standard2of5Checksum,
		Codabar,
		EAN2, EAN5, UPCE, MSI, MSIChecksum, Code11, Pharmacode, Pharmacode2Track, GS1128,
		Postnet, Planet, RMS4CC, KIX, IMB,
		QR, DataMatrix, PDF417, Aztec,
	}
}

// String returns the milon-style name.
func (t Type) String() string { return string(t) }

// Valid reports whether t is one of the supported types.
func (t Type) Valid() bool {
	for _, known := range Types() {
		if t == known {
			return true
		}
	}

	return false
}

// Is2D reports whether t is a 2D (matrix or stacked) type.
func (t Type) Is2D() bool {
	switch t {
	case QR, DataMatrix, PDF417, Aztec:
		return true
	}

	return false
}

// ParseType reads a type name. Case, spaces, "-" and "_" are ignored, and the
// descriptive aliases "code128", "ean-13", "upc-a", "itf", "qr", "dm" and
// others parse too. Unknown names wrap [ErrUnsupportedType].
func ParseType(s string) (Type, error) {
	normal := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == ' ' {
			return -1
		}

		return r
	}, strings.ToLower(strings.TrimSpace(s)))

	switch normal {
	case "c128", "code128":
		return Code128, nil
	case "c128a", "code128a":
		return Code128A, nil
	case "c128b", "code128b":
		return Code128B, nil
	case "c128c", "code128c":
		return Code128C, nil
	case "c39", "code39":
		return Code39, nil
	case "c39+", "code39+", "code39checksum":
		return Code39Checksum, nil
	case "c39e", "code39e", "code39ext", "code39extended":
		return Code39Ext, nil
	case "c39e+", "code39e+", "code39extchecksum", "code39extendedchecksum":
		return Code39ExtChecksum, nil
	case "c93", "code93":
		return Code93, nil
	case "c93e", "code93e", "code93ext", "code93extended":
		return Code93Ext, nil
	case "ean13", "ean":
		return EAN13, nil
	case "ean8":
		return EAN8, nil
	case "upca", "upc":
		return UPCA, nil
	case "i25", "itf", "interleaved2of5":
		return ITF, nil
	case "i25+", "itf+", "itfchecksum":
		return ITFChecksum, nil
	case "s25", "standard2of5", "industrial2of5":
		return Standard2of5, nil
	case "s25+", "standard2of5+", "standard2of5checksum":
		return Standard2of5Checksum, nil
	case "codabar", "nw7":
		return Codabar, nil
	case "qrcode", "qr":
		return QR, nil
	case "datamatrix", "dm":
		return DataMatrix, nil
	case "pdf417":
		return PDF417, nil
	case "aztec":
		return Aztec, nil
	case "ean2":
		return EAN2, nil
	case "ean5":
		return EAN5, nil
	case "upce":
		return UPCE, nil
	case "msi":
		return MSI, nil
	case "msi+", "msichecksum":
		return MSIChecksum, nil
	case "code11", "c11":
		return Code11, nil
	case "pharma", "pharmacode":
		return Pharmacode, nil
	case "pharma2t", "pharmacode2t", "pharmacode2track":
		return Pharmacode2Track, nil
	case "gs1128", "ean128", "ucc128":
		return GS1128, nil
	case "postnet":
		return Postnet, nil
	case "planet":
		return Planet, nil
	case "rms4cc":
		return RMS4CC, nil
	case "kix":
		return KIX, nil
	case "imb":
		return IMB, nil
	}

	return "", fmt.Errorf("%w: unknown barcode type %q", ErrUnsupportedType, s)
}

// ECLevel is the error correction level of a QR code. Higher levels survive
// more damage and make the code bigger.
type ECLevel string

// QR error correction levels.
const (
	// LevelL recovers about 7 percent of the code.
	LevelL ECLevel = "L"
	// LevelM recovers about 15 percent of the code. It is the default.
	LevelM ECLevel = "M"
	// LevelQ recovers about 25 percent of the code.
	LevelQ ECLevel = "Q"
	// LevelH recovers about 30 percent of the code.
	LevelH ECLevel = "H"
)

// ParseECLevel reads L, M, Q or H, ignoring case. It wraps
// [ErrInvalidOption] for anything else.
func ParseECLevel(s string) (ECLevel, error) {
	switch level := ECLevel(strings.ToUpper(strings.TrimSpace(s))); level {
	case LevelL, LevelM, LevelQ, LevelH:
		return level, nil
	}

	return "", fmt.Errorf("%w: unknown error correction level %q, use L, M, Q or H", ErrInvalidOption, s)
}
