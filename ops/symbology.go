package ops

import (
	"strings"
)

// Symbology names the bar codes of contract/openapi.yaml, shared by labels and receipts.
type Symbology string

const (
	Code128 Symbology = "code128"
	GS1128  Symbology = "gs1-128"
	EAN13   Symbology = "ean-13"
	EAN8    Symbology = "ean-8"
	UPCA    Symbology = "upc-a"
	Code39  Symbology = "code39"
	ITF     Symbology = "itf"
	Code93  Symbology = "code93"
	Codabar Symbology = "codabar"
)

// BarData checks bar code data and gives it as the printer commands take it: EAN and UPC without the check digit
// (the printers add it; a check digit given is verified, GS1 General Specifications 7.9.1), the others as given.
// It returns false when the symbology cannot encode the data.
func BarData(s Symbology, data string) (string, bool) {
	if data == "" {
		return "", false
	}
	switch s {
	case EAN13, EAN8, UPCA:
		n := map[Symbology]int{EAN13: 12, EAN8: 7, UPCA: 11}[s]
		if !digits(data) || (len(data) != n && len(data) != n+1) {
			return "", false
		}
		if len(data) == n+1 && gs1Check(data[:n]) != data[n] {
			return "", false
		}
		return data[:n], true
	case Code39:
		// ISO/IEC 16388 4.2: the 43 data characters.
		for _, r := range data {
			if !strings.ContainsRune("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ -.$/+%", r) {
				return "", false
			}
		}
	case ITF:
		// ISO/IEC 16390: digits in pairs.
		if !digits(data) || len(data)%2 != 0 {
			return "", false
		}
	case Codabar:
		// AIM USS-Codabar: start and stop characters A to D around 0-9 and -$:/.+ (https://en.wikipedia.org/wiki/Codabar).
		if len(data) < 3 || !strings.ContainsRune("ABCD", rune(data[0])) || !strings.ContainsRune("ABCD", rune(data[len(data)-1])) {
			return "", false
		}
		for _, r := range data[1 : len(data)-1] {
			if !strings.ContainsRune("0123456789-$:/.+", r) {
				return "", false
			}
		}
	case Code128, Code93:
		// ISO/IEC 15417 and AIM USS-93: every ASCII character, through the shift and function characters.
		for _, r := range data {
			if r > 0x7F {
				return "", false
			}
		}
	case GS1128:
		if _, ok := GS1Elements(data); !ok {
			return "", false
		}
	default:
		return "", false
	}
	return data, true
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// gs1Check is the GS1 modulo 10 check digit of the digits (GS1 General Specifications 7.9.1).
func gs1Check(s string) byte {
	sum := 0
	for i := len(s) - 1; i >= 0; i-- {
		d := int(s[i] - '0')
		if (len(s)-1-i)%2 == 0 {
			d *= 3
		}
		sum += d
	}
	return byte('0' + (10-sum%10)%10)
}

type GS1Element struct{ AI, Value string }

// GS1Elements parses GS1 data written as "(AI)value(AI)value": AIs of 2 to 4 digits, values of printable ASCII
// without brackets (GS1 General Specifications 4.15, the human readable interpretation), each of the length its AI
// predefines when it predefines one.
func GS1Elements(s string) ([]GS1Element, bool) {
	var out []GS1Element
	for s != "" {
		if s[0] != '(' {
			return nil, false
		}
		end := strings.IndexByte(s, ')')
		if end < 3 || end > 5 || !digits(s[1:end]) {
			return nil, false
		}
		e := GS1Element{AI: s[1:end]}
		s = s[end+1:]
		next := strings.IndexByte(s, '(')
		if next < 0 {
			next = len(s)
		}
		e.Value = s[:next]
		if e.Value == "" || strings.ContainsFunc(e.Value, func(r rune) bool { return r < 0x21 || r > 0x7E || r == ')' }) {
			return nil, false
		}
		if n, fixed := GS1PredefinedLength(e.AI); fixed && len(e.AI)+len(e.Value) != n {
			return nil, false
		}
		out = append(out, e)
		s = s[next:]
	}
	return out, len(out) > 0
}

// GS1PredefinedLength is the length of AI plus value for the AIs whose first two digits predefine it, GS1 General
// Specifications 24.0 figure 7.8.5-2 (the barcode Gear's ops/gs1.go keeps the same table).
func GS1PredefinedLength(ai string) (int, bool) {
	switch ai[:2] {
	case "00":
		return 20, true
	case "01", "02", "03", "41":
		return 16, true
	case "04":
		return 18, true
	case "11", "12", "13", "14", "15", "16", "17", "18", "19":
		return 8, true
	case "20":
		return 4, true
	case "31", "32", "33", "34", "35", "36":
		return 10, true
	}
	return 0, false
}
