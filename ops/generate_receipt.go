package ops

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ZhijieGears/printcmd/gen"
)

// The commands are as the Epson ESC/POS Command Reference
// (https://download4.epson.biz/sec_pubs/pos/reference_en/escpos/index.html) defines them, under each command's page.

// CodeTable is one of the printer's character code tables: the n of ESC t n and its encoding (《ESC/POS Command Reference》).
type CodeTable struct {
	N       int
	Charset Charset
}

type Printer struct {
	Tables    []CodeTable
	Multibyte gen.Multibyte
	multi     Charset
}

type ReceiptOptions struct {
	Printer
	Columns int
	Replace bool
}

// epsonTables are Epson's numbers for the code tables (ESC t, the table of n), in the order they are tried: Western
// European first, then Central European, Turkish, Greek, Cyrillic, Baltic, Icelandic, Hebrew, Arabic and Vietnamese,
// so that a character common to several tables comes from the one its language uses most (《ESC/POS Command Reference》).
var epsonTables = []struct {
	n int
	e gen.Encoding
}{
	{0, gen.EncodingCp437}, {16, gen.EncodingWindows1252}, {19, gen.EncodingCp858}, {2, gen.EncodingCp850},
	{3, gen.EncodingCp860}, {4, gen.EncodingCp863}, {5, gen.EncodingCp865}, {18, gen.EncodingCp852},
	{39, gen.EncodingIso88592}, {40, gen.EncodingIso885915}, {45, gen.EncodingWindows1250}, {13, gen.EncodingCp857},
	{48, gen.EncodingWindows1254}, {14, gen.EncodingCp737}, {38, gen.EncodingCp869}, {15, gen.EncodingIso88597},
	{47, gen.EncodingWindows1253}, {17, gen.EncodingCp866}, {34, gen.EncodingCp855}, {46, gen.EncodingWindows1251},
	{33, gen.EncodingCp775}, {51, gen.EncodingWindows1257}, {35, gen.EncodingCp861}, {36, gen.EncodingCp862},
	{49, gen.EncodingWindows1255}, {37, gen.EncodingCp864}, {50, gen.EncodingWindows1256}, {52, gen.EncodingWindows1258},
}

// PrinterOf reads the code tables (Epson's when none are given) and the multibyte encoding; an error is an invalid
// request (《ESC/POS Command Reference》).
func PrinterOf(tables gen.CodeTables, multibyte gen.OptMultibyte) (Printer, error) {
	p := Printer{Multibyte: multibyte.Or(gen.MultibyteNone)}
	if len(tables) == 0 {
		for _, t := range epsonTables {
			p.Tables = append(p.Tables, CodeTable{N: t.n, Charset: CharsetOf(t.e)})
		}
	}
	for _, t := range tables {
		c := CharsetOf(t.Encoding)
		if c.Multibyte() {
			return p, &RequestError{Detail: fmt.Sprintf("code table %d: %s is not a single-byte encoding; multibyte encodings go in multibyte", t.Table, t.Encoding)}
		}
		p.Tables = append(p.Tables, CodeTable{N: t.Table, Charset: c})
	}
	if e, ok := map[gen.Multibyte]gen.Encoding{
		gen.MultibyteGb18030: gen.EncodingGb18030, gen.MultibyteBig5: gen.EncodingBig5, gen.MultibyteShiftJis: gen.EncodingShiftJis,
		gen.MultibyteEucKr: gen.EncodingEucKr, gen.MultibyteUtf8: gen.EncodingUtf8,
	}[p.Multibyte]; ok {
		p.multi = CharsetOf(e)
	}
	return p, nil
}

func ReceiptOptionsOf(req *gen.ReceiptRequest) (ReceiptOptions, error) {
	p, err := PrinterOf(req.CodeTables, req.Multibyte)
	return ReceiptOptions{Printer: p, Columns: req.Columns.Or(48), Replace: req.Unencodable.Or(gen.UnencodableReject) == gen.UnencodableReplace}, err
}

// Dot widths of the characters: font A 12 dots, font B 9 dots, a multibyte (Kanji) character 24 dots, before the
// width scale (ESC M, GS !; the 80 mm TM-T88 series, 576 dots for 48 columns of font A) (《ESC/POS Command Reference》).
const (
	fontADots = 12
	fontBDots = 9
	wideDots  = 24
)

// receiptState is what the printer has been told so far in one receipt, so that a command is written only when its
// setting changes. ESC @ starts every receipt with the defaults: font A, no emphasis, no underline, size 1, no
// reverse, left alignment, code table 0, Kanji mode off.
type receiptState struct {
	o              ReceiptOptions
	buf            bytes.Buffer
	font           gen.ReceiptBlockFont
	bold, reverse  bool
	underline      int
	wScale, hScale int
	align          gen.Align
	table          int
	kanji          bool
}

// GenerateReceipt writes one receipt in ESC/POS (《ESC/POS Command Reference》).
func GenerateReceipt(o ReceiptOptions, r gen.Receipt) gen.CommandResult {
	s := &receiptState{o: o, font: gen.ReceiptBlockFontA, wScale: 1, hScale: 1, align: gen.AlignLeft, table: -1}
	for k, t := range o.Tables {
		if t.N == 0 {
			s.table = k
			break
		}
	}
	s.buf.WriteString("\x1b@")
	if o.Multibyte == gen.MultibyteUtf8 {
		// FS ( C function 48: select the character encoding system, m 2 UTF-8 (《ESC/POS Command Reference》).
		s.buf.WriteString("\x1c(C\x02\x000\x02")
	}
	if o.Multibyte == gen.MultibyteShiftJis {
		// FS C 1: Shift JIS (《ESC/POS Command Reference》).
		s.buf.WriteString("\x1cC\x01")
	}
	var p Problems
	for i, b := range r.Blocks {
		s.block(&p, i, b)
	}
	s.setKanji(false)
	return Result(s.buf.Bytes(), p)
}

func (s *receiptState) block(p *Problems, i int, b gen.ReceiptBlock) {
	missing := func(f string) bool { p.add(ProblemMissing, i, f); return true }
	switch b.Type {
	case gen.ReceiptBlockTypeText:
		if b.Text.Value == "" && missing("text") {
			return
		}
		s.style(b)
		s.setAlign(b.Align.Or(gen.AlignLeft))
		adv := s.advance()
		for _, line := range wrap(b.Text.Value, s.o.Columns*fontADots, adv) {
			s.text(p, i, line)
			s.buf.WriteByte('\n')
		}
	case gen.ReceiptBlockTypeRow:
		if len(b.Cells) == 0 && missing("cells") {
			return
		}
		s.style(b)
		s.setAlign(gen.AlignLeft)
		s.row(p, i, b.Cells)
	case gen.ReceiptBlockTypeFeed:
		// ESC d n: print and feed n lines (《ESC/POS Command Reference》).
		s.buf.Write([]byte{0x1b, 'd', u8(b.Lines.Or(1))})
	case gen.ReceiptBlockTypeBarcode:
		if (!b.Symbology.Set && missing("symbology")) || (b.Data.Value == "" && missing("data")) {
			return
		}
		s.barcode(p, i, b)
	case gen.ReceiptBlockTypeQr:
		if b.Data.Value == "" && missing("data") {
			return
		}
		s.qr(b)
	case gen.ReceiptBlockTypeImage:
		if !b.Image.Set && missing("image") {
			return
		}
		s.image(p, i, b)
	case gen.ReceiptBlockTypeCut:
		// GS V function B: feed to the cutting position and cut, m 65 full and 66 partial (《ESC/POS Command Reference》).
		m := byte(65)
		if b.Partial.Or(false) {
			m = 66
		}
		s.buf.Write([]byte{0x1d, 'V', m, 0})
	case gen.ReceiptBlockTypeDrawer:
		// ESC p m t1 t2: m 0 connector pin 2, 1 pin 5; on 25 x 2 ms, off 250 x 2 ms.
		m := byte(0)
		if b.Pin.Or(gen.ReceiptBlockPin2) == gen.ReceiptBlockPin5 {
			m = 1
		}
		s.buf.Write([]byte{0x1b, 'p', m, 25, 250})
	}
}

func (s *receiptState) style(b gen.ReceiptBlock) {
	if f := b.Font.Or(gen.ReceiptBlockFontA); f != s.font {
		// ESC M n: 0 font A, 1 font B (《ESC/POS Command Reference》).
		n := byte(0)
		if f == gen.ReceiptBlockFontB {
			n = 1
		}
		s.buf.Write([]byte{0x1b, 'M', n})
		s.font = f
	}
	if v := b.Bold.Or(false); v != s.bold {
		// ESC E n: emphasized on or off (《ESC/POS Command Reference》).
		s.buf.Write([]byte{0x1b, 'E', boolByte(v)})
		s.bold = v
	}
	if u := int(b.Underline.Or(gen.ReceiptBlockUnderline0)); u != s.underline {
		// ESC - n: underline 0, 1 or 2 dots thick; FS - n the same for Kanji characters (《ESC/POS Command Reference》).
		s.buf.Write([]byte{0x1b, '-', u8(u)})
		if s.o.multi.name != "" && s.o.Multibyte != gen.MultibyteUtf8 {
			s.buf.Write([]byte{0x1c, '-', u8(u)})
		}
		s.underline = u
	}
	if w, h := b.WidthScale.Or(1), b.HeightScale.Or(1); w != s.wScale || h != s.hScale {
		// GS ! n: width scale - 1 in the high nibble, height scale - 1 in the low nibble (《ESC/POS Command Reference》).
		s.buf.Write([]byte{0x1d, '!', u8((w-1)<<4 | (h - 1))})
		s.wScale, s.hScale = w, h
	}
	if v := b.Reverse.Or(false); v != s.reverse {
		// GS B n: white/black reverse print on or off (《ESC/POS Command Reference》).
		s.buf.Write([]byte{0x1d, 'B', boolByte(v)})
		s.reverse = v
	}
}

func (s *receiptState) setAlign(a gen.Align) {
	if a == s.align {
		return
	}
	// ESC a n: 0 left, 1 centred, 2 right (《ESC/POS Command Reference》).
	s.buf.Write([]byte{0x1b, 'a', map[gen.Align]byte{gen.AlignLeft: 0, gen.AlignCenter: 1, gen.AlignRight: 2}[a]})
	s.align = a
}

func (s *receiptState) setKanji(on bool) {
	if on == s.kanji {
		return
	}
	// FS & enters Kanji character mode, FS . leaves it (《ESC/POS Command Reference》).
	if on {
		s.buf.WriteString("\x1c&")
	} else {
		s.buf.WriteString("\x1c.")
	}
	s.kanji = on
}

func boolByte(v bool) byte {
	if v {
		return 1
	}
	return 0
}

func (s *receiptState) advance() func(rune) int {
	narrow := fontADots
	if s.font == gen.ReceiptBlockFontB {
		narrow = fontBDots
	}
	return func(r rune) int {
		if wide(r) {
			return wideDots * s.wScale
		}
		return narrow * s.wScale
	}
}

func (s *receiptState) text(p *Problems, i int, line string) {
	for _, r := range line {
		switch {
		case rightToLeft(r):
			p.add(ProblemScript, i, string(r))
			return
		case r < 0x20 || r == 0x7F:
			s.unencodable(p, i, r)
		case s.o.Multibyte == gen.MultibyteUtf8:
			s.buf.Write(utf8.AppendRune(nil, r))
		default:
			s.rune(p, i, r)
		}
	}
}

func (s *receiptState) rune(p *Problems, i int, r rune) {
	var one [4]byte
	if cur := s.table; cur >= 0 {
		if b, ok := s.o.Tables[cur].Charset.Rune(one[:0], r); ok {
			if b[0] >= 0x80 {
				s.setKanji(false)
			}
			s.buf.Write(b)
			return
		}
	}
	for k, t := range s.o.Tables {
		if b, ok := t.Charset.Rune(one[:0], r); ok {
			s.setKanji(false)
			s.buf.Write([]byte{0x1b, 't', u8(t.N)})
			s.table = k
			s.buf.Write(b)
			return
		}
	}
	if s.o.multi.name != "" {
		if b, ok := s.o.multi.Rune(nil, r); ok && len(b) > 1 {
			s.setKanji(true)
			s.buf.Write(b)
			return
		}
	}
	s.unencodable(p, i, r)
}

func (s *receiptState) unencodable(p *Problems, i int, r rune) {
	if !s.o.Replace {
		p.add(ProblemUnencodable, i, string(r))
		return
	}
	s.buf.WriteByte('?')
}

func (s *receiptState) row(p *Problems, i int, cells []gen.ReceiptBlockCellsItem) {
	adv := s.advance()
	space := adv(' ')
	cols := make([][]string, len(cells))
	n := 0
	total := 0
	for k, c := range cells {
		total += c.Width
		cols[k] = wrap(c.Text, c.Width*fontADots, adv)
		n = max(n, len(cols[k]))
	}
	if total > s.o.Columns {
		p.add(ProblemPixels, i, "cells")
		return
	}
	for line := 0; line < n; line++ {
		var b strings.Builder
		for k, c := range cells {
			text := ""
			if line < len(cols[k]) {
				text = cols[k][line]
			}
			used := 0
			for _, r := range text {
				used += adv(r)
			}
			free := (c.Width*fontADots - used) / space
			left := alignOffset(c.Align.Or(gen.AlignLeft), free)
			b.WriteString(strings.Repeat(" ", left) + text + strings.Repeat(" ", free-left))
		}
		s.text(p, i, strings.TrimRight(b.String(), " "))
		s.buf.WriteByte('\n')
	}
}

func (s *receiptState) barcode(p *Problems, i int, b gen.ReceiptBlock) {
	sym := Symbology(b.Symbology.Value)
	data, ok := BarData(sym, b.Data.Value)
	if !ok {
		p.add(ProblemData, i, b.Data.Value)
		return
	}
	m := b.Module.Or(3)
	if m < 2 || m > 6 {
		p.add(ProblemUnsupported, i, "module")
		return
	}
	if sym == Code128 {
		if digits(data) && len(data) >= 4 && len(data)%2 == 0 {
			pairs := []byte("{C")
			for k := 0; k < len(data); k += 2 {
				pairs = append(pairs, (data[k]-'0')*10+data[k+1]-'0')
			}
			data = string(pairs)
		} else {
			data = "{B" + strings.ReplaceAll(data, "{", "{{")
		}
	}
	if len(data) > 255 {
		p.add(ProblemData, i, b.Data.Value)
		return
	}
	s.setKanji(false)
	s.setAlign(b.Align.Or(gen.AlignLeft))
	// GS H n: HRI characters 0 not printed, 2 below; GS h n: height; GS w n: module width 2 to 6 (《ESC/POS Command Reference》).
	hri := byte(0)
	if b.HumanReadable.Or(true) {
		hri = 2
	}
	s.buf.Write([]byte{0x1d, 'H', hri, 0x1d, 'h', u8(b.Height.Or(80)), 0x1d, 'w', u8(m)})
	// GS k function B: m 65 UPC-A, 67 JAN13 (EAN13), 68 JAN8 (EAN8), 69 CODE39, 70 ITF, 71 CODABAR, 72 CODE93, 73
	// CODE128, then n the data length (《ESC/POS Command Reference》).
	code := map[Symbology]byte{UPCA: 65, EAN13: 67, EAN8: 68, Code39: 69, ITF: 70, Codabar: 71, Code93: 72, Code128: 73}[sym]
	s.buf.Write([]byte{0x1d, 'k', code, u8(len(data))})
	s.buf.WriteString(data)
	s.buf.WriteByte('\n')
}

func (s *receiptState) qr(b gen.ReceiptBlock) {
	data := b.Data.Value
	m := b.Module.Or(6)
	s.setKanji(false)
	s.setAlign(b.Align.Or(gen.AlignLeft))
	ecc := map[gen.ReceiptBlockEcc]byte{gen.ReceiptBlockEccL: 48, gen.ReceiptBlockEccM: 49, gen.ReceiptBlockEccQ: 50, gen.ReceiptBlockEccH: 51}[b.Ecc.Or(gen.ReceiptBlockEccM)]
	// GS ( k, cn 49 (QR Code): function 165 model 2, 167 module size, 169 error correction level (48 L to 51 H), 180
	// store the data (pL pH count the data plus 3), 181 print the symbol (《ESC/POS Command Reference》).
	s.buf.Write([]byte{0x1d, '(', 'k', 4, 0, 49, 65, 50, 0})
	s.buf.Write([]byte{0x1d, '(', 'k', 3, 0, 49, 67, u8(m)})
	s.buf.Write([]byte{0x1d, '(', 'k', 3, 0, 49, 69, ecc})
	n := len(data) + 3
	s.buf.Write([]byte{0x1d, '(', 'k', u8(n % 256), u8(n / 256), 49, 80, 48})
	s.buf.WriteString(data)
	s.buf.Write([]byte{0x1d, '(', 'k', 3, 0, 49, 81, 48})
	s.buf.WriteByte('\n')
}

func (s *receiptState) image(p *Problems, i int, b gen.ReceiptBlock) {
	m, kind := MonoImage(b.Image.Value, b.Threshold.Or(128))
	if kind != "" {
		p.add(kind, i, "")
		return
	}
	if m.Width > s.o.Columns*fontADots || m.Height > 0xFFFF {
		p.add(ProblemPixels, i, "")
		return
	}
	s.setKanji(false)
	s.setAlign(b.Align.Or(gen.AlignLeft))
	// GS v 0 m xL xH yL yH: raster bit image, m 0 normal, x the bytes in a row, y the rows; a set bit prints (《ESC/POS Command Reference》).
	s.buf.Write([]byte{0x1d, 'v', '0', 0, u8(m.Stride % 256), u8(m.Stride / 256), u8(m.Height % 256), u8(m.Height / 256)})
	s.buf.Write(m.Bits)
}

// u8 is a parameter byte: contract/openapi.yaml bounds every value passed here to 0 to 255, or it is half of a byte pair.
func u8(n int) byte { return byte(n & 0xFF) } //nolint:gosec // masked to one byte
