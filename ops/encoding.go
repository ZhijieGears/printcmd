package ops

import (
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/unicode/norm"

	"github.com/ZhijieGears/printcmd/gen"
)

// Charset writes characters in one character encoding: the code page or the multibyte encoding of contract/openapi.yaml
// Encoding.
type Charset struct {
	name  gen.Encoding
	table *charmap.Charmap
	own   *[256]rune
	multi encoding.Encoding
}

func CharsetOf(e gen.Encoding) Charset {
	c := Charset{name: e}
	for _, t := range ownTables {
		if t.e == e {
			c.own = t.table
		}
	}
	for _, m := range multibyteEncodings {
		if m.e == e {
			c.multi = m.enc
		}
	}
	for _, m := range charmaps {
		if m.e == e {
			c.table = m.table
		}
	}
	return c
}

var ownTables = []struct {
	e     gen.Encoding
	table *[256]rune
}{
	{gen.EncodingCp737, &cp737},
	{gen.EncodingCp775, &cp775},
	{gen.EncodingCp857, &cp857},
	{gen.EncodingCp861, &cp861},
	{gen.EncodingCp864, &cp864},
	{gen.EncodingCp869, &cp869},
}

var multibyteEncodings = []struct {
	e   gen.Encoding
	enc encoding.Encoding
}{
	{gen.EncodingShiftJis, japanese.ShiftJIS},
	{gen.EncodingGbk, simplifiedchinese.GBK},
	{gen.EncodingGb18030, simplifiedchinese.GB18030},
	{gen.EncodingEucKr, korean.EUCKR},
	{gen.EncodingBig5, traditionalchinese.Big5},
}

// charmaps are the single-byte encodings golang.org/x/text v0.44.0 has; the others are in codepage_tables.go.
var charmaps = []struct {
	e     gen.Encoding
	table *charmap.Charmap
}{
	{gen.EncodingCp437, charmap.CodePage437},
	{gen.EncodingCp850, charmap.CodePage850},
	{gen.EncodingCp852, charmap.CodePage852},
	{gen.EncodingCp855, charmap.CodePage855},
	{gen.EncodingCp858, charmap.CodePage858},
	{gen.EncodingCp860, charmap.CodePage860},
	{gen.EncodingCp862, charmap.CodePage862},
	{gen.EncodingCp863, charmap.CodePage863},
	{gen.EncodingCp865, charmap.CodePage865},
	{gen.EncodingCp866, charmap.CodePage866},
	{gen.EncodingWindows874, charmap.Windows874},
	{gen.EncodingWindows1250, charmap.Windows1250},
	{gen.EncodingWindows1251, charmap.Windows1251},
	{gen.EncodingWindows1252, charmap.Windows1252},
	{gen.EncodingWindows1253, charmap.Windows1253},
	{gen.EncodingWindows1254, charmap.Windows1254},
	{gen.EncodingWindows1255, charmap.Windows1255},
	{gen.EncodingWindows1256, charmap.Windows1256},
	{gen.EncodingWindows1257, charmap.Windows1257},
	{gen.EncodingWindows1258, charmap.Windows1258},
	{gen.EncodingIso88591, charmap.ISO8859_1},
	{gen.EncodingIso88592, charmap.ISO8859_2},
	{gen.EncodingIso88593, charmap.ISO8859_3},
	{gen.EncodingIso88594, charmap.ISO8859_4},
	{gen.EncodingIso88595, charmap.ISO8859_5},
	{gen.EncodingIso88596, charmap.ISO8859_6},
	{gen.EncodingIso88597, charmap.ISO8859_7},
	{gen.EncodingIso88598, charmap.ISO8859_8},
	{gen.EncodingIso88599, charmap.ISO8859_9},
	{gen.EncodingIso885910, charmap.ISO8859_10},
	{gen.EncodingIso885915, charmap.ISO8859_15},
}

func (c Charset) Name() gen.Encoding { return c.name }

func (c Charset) Multibyte() bool { return c.multi != nil || c.name == gen.EncodingUtf8 }

// Rune appends the bytes of one character, or reports that the encoding has none for it. A character missing as a
// whole is written canonically decomposed when every part is there, its base composed with one of its marks where
// that helps (Vietnamese in windows-1258 keeps "ê" and writes the dot below of "ệ" as a combining character; Unicode
// Standard 3.7 and 3.11: marks of different combining classes may be reordered).
func (c Charset) Rune(dst []byte, r rune) ([]byte, bool) {
	if out, ok := c.rune(dst, r); ok {
		return out, true
	}
	var buf [utf8.UTFMax]byte
	parts := []rune(norm.NFD.String(string(buf[:utf8.EncodeRune(buf[:], r)])))
	if len(parts) < 2 {
		return dst, false
	}
	for k := 0; k < len(parts); k++ {
		first := parts[0]
		rest := parts[1:]
		if k > 0 {
			composed := []rune(norm.NFC.String(string([]rune{parts[0], parts[k]})))
			if len(composed) != 1 {
				continue
			}
			first = composed[0]
			rest = append(append([]rune{}, parts[1:k]...), parts[k+1:]...)
		}
		out, ok := c.rune(dst, first)
		for _, p := range rest {
			if !ok {
				break
			}
			out, ok = c.rune(out, p)
		}
		if ok {
			return out, true
		}
	}
	return dst, false
}

func (c Charset) rune(dst []byte, r rune) ([]byte, bool) {
	switch {
	case r < 0x80 && c.own == nil:
		return append(dst, byte(r)), true //nolint:gosec // r is below 0x80
	case c.name == gen.EncodingUtf8:
		return utf8.AppendRune(dst, r), true
	case c.table != nil:
		b, ok := c.table.EncodeRune(r)
		return append(dst, b), ok
	case c.own != nil:
		for i, t := range c.own {
			if t == r && t != unicode.ReplacementChar {
				return append(dst, byte(i)), true
			}
		}
		return dst, false
	default:
		var buf [utf8.UTFMax]byte
		out, err := c.multi.NewEncoder().Bytes(buf[:utf8.EncodeRune(buf[:], r)])
		if err != nil {
			return dst, false
		}
		return append(dst, out...), true
	}
}

func (c Charset) Has(r rune) bool {
	var buf [8]byte
	_, ok := c.Rune(buf[:0], r)
	return ok
}

// Decode reads the first character of b: the character and the bytes it took, with U+FFFD for a byte or sequence
// the encoding does not define. Multibyte sequences are as long as their lead byte says: GB 18030 four bytes when
// the second is a digit (GB 18030-2022 4.1), Shift JIS two bytes after 0x81 to 0x9F and 0xE0 to 0xFC (JIS X 0208
// annex 1), the others two bytes after a byte of 0x81 or above.
func (c Charset) Decode(b []byte) (rune, int) {
	switch {
	case len(b) == 0:
		return utf8.RuneError, 0
	case c.name == gen.EncodingUtf8:
		return utf8.DecodeRune(b)
	case c.table != nil:
		return c.table.DecodeByte(b[0]), 1
	case c.own != nil:
		return c.own[b[0]], 1
	case b[0] < 0x80:
		return rune(b[0]), 1
	}
	n := 2
	if c.name == gen.EncodingShiftJis && (b[0] < 0x81 || (b[0] > 0x9F && b[0] < 0xE0) || b[0] > 0xFC) {
		n = 1
	}
	if c.name == gen.EncodingGb18030 && len(b) > 1 && b[1] >= '0' && b[1] <= '9' {
		n = 4
	}
	if len(b) < n {
		return utf8.RuneError, len(b)
	}
	out, err := c.multi.NewDecoder().Bytes(b[:n])
	if err != nil {
		return utf8.RuneError, n
	}
	r, _ := utf8.DecodeRune(out)
	return r, n
}
