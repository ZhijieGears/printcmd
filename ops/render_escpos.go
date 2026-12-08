package ops

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ZhijieGears/printcmd/gen"
)

// EscposToTSPL reads ESC/POS bytes as an Epson printer would (Epson ESC/POS Command Reference,
// https://download4.epson.biz/sec_pubs/pos/reference_en/escpos/index.html) and lays the receipt out as one TSPL label
// of the paper's width, so that the renderer of labels draws receipts too: every character a TEXT at its cell (font
// "2", 12 x 20 dots, for the narrow characters; the Asian bitmap font TSS24.BF2 for the wide ones, the only CJK
// glyphs labelize 1.13.0 has), bar codes, QR codes and raster images as their TSPL commands, a dashed line where the
// paper is cut (TSPL/TSPL2 Programming Manual 3.0). It returns false when the data holds nothing printable.
func EscposToTSPL(data []byte, p Printer, paper, dpmm int) ([]byte, bool) {
	r := &escposReader{p: p, paper: paper, dpmm: dpmm, spacing: escposLineSpacing(dpmm), utf8: p.Multibyte == gen.MultibyteUtf8}
	r.reset()
	r.read(data)
	r.flush(false)
	if r.fields.Len() == 0 {
		return nil, false
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "SIZE %d dot,%d dot\r\nGAP 0,0\r\nCODEPAGE UTF-8\r\nCLS\r\n", paper, max(r.y, 8))
	out.Write(r.fields.Bytes())
	out.WriteString("PRINT 1\r\n")
	return out.Bytes(), true
}

// escposLineSpacing is the default line spacing, 1/6 inch (ESC 2), in dots (《ESC/POS Command Reference》).
func escposLineSpacing(dpmm int) int { return (dpmm*254 + 30) / 60 }

type escposChar struct {
	r      rune
	w, h   int
	bold   bool
	under  int
	rev    bool
	cellW  int
	cellH  int
	wScale int
	hScale int
	narrow bool
}

type escposReader struct {
	p       Printer
	paper   int
	dpmm    int
	spacing int
	fields  bytes.Buffer
	y       int

	line           []escposChar
	font           byte
	bold, rev      bool
	under          int
	wScale, hScale int
	align          byte
	table          int
	kanji, utf8    bool

	barH, barW int
	hri        byte
	qrSize     int
	qrEcc      byte
	qrData     []byte
}

func (r *escposReader) reset() {
	r.spacing = escposLineSpacing(r.dpmm)
	r.font, r.bold, r.rev, r.under, r.wScale, r.hScale, r.align = 0, false, false, 0, 1, 1, 0
	r.kanji = false
	r.table = -1
	for k, t := range r.p.Tables {
		if t.N == 0 {
			r.table = k
			break
		}
	}
	r.barH, r.barW, r.hri, r.qrSize, r.qrEcc = 162, 3, 0, 3, 'M'
}

func (r *escposReader) read(b []byte) {
	arg := func(i, n int) []byte {
		if i+n > len(b) {
			return make([]byte, n)
		}
		return b[i : i+n]
	}
	for i := 0; i < len(b); {
		c := b[i]
		switch c {
		case 0x0A:
			r.flush(true)
			i++
		case 0x09:
			for n := 0; n < 1+(8-len(r.line)%8)%8; n++ {
				r.char(' ')
			}
			i++
		case 0x1B:
			i = r.esc(b, i, arg)
		case 0x1D:
			i = r.gs(b, i, arg)
		case 0x1C:
			i = r.fs(b, i, arg)
		case 0x10:
			i += 3
		default:
			if c < 0x20 || c == 0x7F {
				i++
				continue
			}
			ch, n := r.decode(b[i:])
			r.char(ch)
			i += max(n, 1)
		}
	}
}

func (r *escposReader) decode(b []byte) (rune, int) {
	switch {
	case r.utf8:
		return utf8.DecodeRune(b)
	case r.kanji && b[0] >= 0x80 && r.p.multi.name != "":
		return r.p.multi.Decode(b)
	case r.table >= 0:
		return r.p.Tables[r.table].Charset.Decode(b)
	case b[0] < 0x80:
		return rune(b[0]), 1
	}
	return '?', 1
}

func (r *escposReader) esc(b []byte, i int, arg func(int, int) []byte) int {
	if i+1 >= len(b) {
		return len(b)
	}
	switch b[i+1] {
	case '@':
		r.flush(false)
		r.reset()
		return i + 2
	case '!':
		n := arg(i+2, 1)[0]
		r.font, r.bold, r.hScale, r.wScale = n&1, n&8 != 0, 1+int(n>>4&1), 1+int(n>>5&1)
		r.under = int(n >> 7)
		return i + 3
	case 'E', 'G':
		r.bold = arg(i+2, 1)[0]&1 != 0
		return i + 3
	case '-':
		r.under = int(arg(i+2, 1)[0] & 3 % 48)
		return i + 3
	case 'M':
		r.font = arg(i+2, 1)[0] & 1
		return i + 3
	case 'a':
		r.align = arg(i+2, 1)[0] % 48
		return i + 3
	case 't':
		n := int(arg(i+2, 1)[0])
		r.table = -1
		for k, t := range r.p.Tables {
			if t.N == n {
				r.table = k
				break
			}
		}
		return i + 3
	case 'd':
		n := int(arg(i+2, 1)[0])
		r.flush(true)
		r.y += max(n-1, 0) * r.spacing
		return i + 3
	case 'J':
		r.flush(false)
		r.y += int(arg(i+2, 1)[0])
		return i + 3
	case '2':
		r.spacing = escposLineSpacing(r.dpmm)
		return i + 2
	case '3':
		r.spacing = int(arg(i+2, 1)[0])
		return i + 3
	case 'p':
		return i + 5
	case 'c':
		return i + 4
	case 'D':
		j := bytes.IndexByte(b[i+2:], 0)
		if j < 0 {
			return len(b)
		}
		return i + 3 + j
	case '$', '\\':
		return i + 4
	case '*':
		a := arg(i+2, 3)
		n := int(a[1]) + int(a[2])*256
		if a[0] >= 32 {
			n *= 3
		}
		return i + 5 + n
	case 'L', 'S', 'i', 'm', '<':
		return i + 2
	case 'W':
		return i + 10
	}
	return i + 3
}

func (r *escposReader) gs(b []byte, i int, arg func(int, int) []byte) int {
	if i+1 >= len(b) {
		return len(b)
	}
	switch b[i+1] {
	case '!':
		n := arg(i+2, 1)[0]
		r.wScale, r.hScale = 1+int(n>>4&7), 1+int(n&7)
		return i + 3
	case 'B':
		r.rev = arg(i+2, 1)[0]&1 != 0
		return i + 3
	case 'V':
		r.flush(false)
		r.cut()
		if m := arg(i+2, 1)[0]; m >= 65 {
			return i + 4
		}
		return i + 3
	case 'h':
		r.barH = int(arg(i+2, 1)[0])
		return i + 3
	case 'w':
		r.barW = int(arg(i+2, 1)[0])
		return i + 3
	case 'H':
		r.hri = arg(i+2, 1)[0] % 48
		return i + 3
	case 'k':
		return r.barcode(b, i, arg)
	case 'v':
		a := arg(i+2, 6)
		stride, h := int(a[2])+int(a[3])*256, int(a[4])+int(a[5])*256
		end := min(len(b), i+8+stride*h)
		r.raster(b[i+8:end], stride, h)
		return i + 8 + stride*h
	case '(':
		a := arg(i+3, 2)
		n := int(a[0]) + int(a[1])*256
		if b[min(i+2, len(b)-1)] == 'k' {
			r.symbol(arg(i+5, n))
		}
		return i + 5 + n
	case 'L', 'W', 'P', '$', '\\':
		return i + 4
	}
	return i + 3
}

func (r *escposReader) fs(b []byte, i int, arg func(int, int) []byte) int {
	if i+1 >= len(b) {
		return len(b)
	}
	switch b[i+1] {
	case '&':
		r.kanji = true
		return i + 2
	case '.':
		r.kanji = false
		return i + 2
	case '(':
		a := arg(i+3, 2)
		n := int(a[0]) + int(a[1])*256
		if b[min(i+2, len(b)-1)] == 'C' {
			if f := arg(i+5, n); len(f) >= 2 && f[0] == 48 {
				r.utf8 = f[1] == 2 || f[1] == 50
			}
		}
		return i + 5 + n
	case 'S':
		return i + 4
	}
	return i + 3
}

// char adds a character to the line buffer at the current settings: font A 12 x 24 dots, font B 9 x 17, a wide
// character 24 x 24 (TM-T88 series character fonts), times the scales (《ESC/POS Command Reference》).
func (r *escposReader) char(ch rune) {
	cw, chh := 12, 24
	if r.font == 1 {
		cw, chh = 9, 17
	}
	narrow := true
	if wide(ch) {
		cw, chh, narrow = 24, 24, false
	}
	c := escposChar{r: ch, cellW: cw * r.wScale, cellH: chh * r.hScale, wScale: r.wScale, hScale: r.hScale, bold: r.bold, under: r.under, rev: r.rev, narrow: narrow}
	used := 0
	for _, x := range r.line {
		used += x.cellW
	}
	if used+c.cellW > r.paper {
		r.flush(true)
	}
	r.line = append(r.line, c)
}

func (r *escposReader) flush(feed bool) {
	if len(r.line) == 0 {
		if feed {
			r.y += r.spacing
		}
		return
	}
	width, height := 0, 0
	for _, c := range r.line {
		width += c.cellW
		height = max(height, c.cellH)
	}
	x := r.offset(width)
	for _, c := range r.line {
		top := r.y + height - c.cellH
		if c.r != ' ' {
			font, dy := `"2"`, (c.cellH*4)/24
			if !c.narrow {
				font, dy = `"TSS24.BF2"`, 0
			}
			for k := 0; k <= boolInt(c.bold); k++ {
				fmt.Fprintf(&r.fields, "TEXT %d,%d,%s,0,%d,%d,\"%s\"\r\n", x+k, top+dy, font, c.wScale, c.hScale, tsplQuote(string(c.r)))
			}
		}
		if c.rev {
			fmt.Fprintf(&r.fields, "REVERSE %d,%d,%d,%d\r\n", x, top, c.cellW, c.cellH)
		}
		if c.under > 0 {
			fmt.Fprintf(&r.fields, "BAR %d,%d,%d,%d\r\n", x, r.y+height-c.under, c.cellW, c.under)
		}
		x += c.cellW
	}
	r.y += max(height, r.spacing)
	r.line = r.line[:0]
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *escposReader) offset(width int) int {
	switch r.align {
	case 1:
		return max(0, (r.paper-width)/2)
	case 2:
		return max(0, r.paper-width)
	}
	return 0
}

func (r *escposReader) cut() {
	r.y += 8
	for x := 0; x < r.paper; x += 16 {
		fmt.Fprintf(&r.fields, "BAR %d,%d,%d,2\r\n", x, r.y, min(8, r.paper-x))
	}
	r.y += 10
}

func (r *escposReader) raster(bits []byte, stride, h int) {
	r.flush(false)
	if stride == 0 || h == 0 || len(bits) < stride*h {
		return
	}
	// BITMAP: a 0 bit prints, the opposite of GS v 0 (《ESC/POS Command Reference》).
	fmt.Fprintf(&r.fields, "BITMAP %d,%d,%d,%d,0,", r.offset(stride*8), r.y, stride, h)
	for _, b := range bits[:stride*h] {
		r.fields.WriteByte(^b)
	}
	r.fields.WriteString("\r\n")
	r.y += h
}

// barcode reads GS k: function A (m 0 to 6, data up to NUL) and function B (m 65 to 73, a length byte) (《ESC/POS Command Reference》).
func (r *escposReader) barcode(b []byte, i int, arg func(int, int) []byte) int {
	m := arg(i+2, 1)[0]
	var data []byte
	next := 0
	if m <= 6 {
		j := bytes.IndexByte(b[min(i+3, len(b)):], 0)
		if j < 0 {
			return len(b)
		}
		data, next, m = b[i+3:i+3+j], i+4+j, m+65
	} else {
		n := int(arg(i+3, 1)[0])
		data, next = arg(i+4, n), i+4+n
	}
	r.flush(false)
	modules, code, field := escposBar(m, data)
	if code == "" {
		return next
	}
	hr := 0
	if r.hri == 2 || r.hri == 3 {
		hr = 2
	}
	fmt.Fprintf(&r.fields, "BARCODE %d,%d,\"%s\",%d,%d,0,%d,%d,\"%s\"\r\n", r.offset(modules*r.barW), r.y, code, r.barH, hr, r.barW, 3*r.barW, tsplQuote(field))
	r.y += r.barH
	if hr > 0 {
		r.y += 30
	}
	return next
}

// escposBar maps a GS k bar code to the TSPL BARCODE type that draws the same symbol and its data, with its width in
// modules (the symbology's module counts; the wide element of Code 39 and ITF at three modules). Code 93 and Codabar
// are left out: labelize 1.13.0 refuses those TSPL types, and the whole label with them.
func escposBar(m byte, data []byte) (int, string, string) {
	d := string(data)
	n := len(data)
	switch m {
	case 65:
		return 95, "UPCA", d
	case 67:
		return 95, "EAN13", d
	case 68:
		return 67, "EAN8", d
	case 69:
		return (n+2)*16 - 1, "39", strings.Trim(d, "*")
	case 70:
		return 9*n + 9, "25", d
	case 73:
		field, symbols := escpos128(data)
		return 11*(symbols+2) + 13, "128", field
	}
	return 0, "", ""
}

// escpos128 reads Epson's Code 128 data ("{A", "{B", "{C" code sets, "{1" FNC1, "{S" shift, "{{" a brace, code set C
// as values 0 to 99) as the characters it carries, for TSPL's automatic code 128, with the number of symbol
// characters between start and check character that Epson's code sets give (《ESC/POS Command Reference》).
func escpos128(data []byte) (string, int) {
	var out strings.Builder
	set, symbols := byte(0), 0
	for k := 0; k < len(data); k++ {
		c := data[k]
		if c == '{' && k+1 < len(data) {
			k++
			switch data[k] {
			case 'A', 'B', 'C':
				if set != 0 {
					symbols++
				}
				set = data[k]
				continue
			case '{':
				c = '{'
			default:
				symbols++
				continue
			}
		}
		symbols++
		if set == 'C' {
			fmt.Fprintf(&out, "%02d", c%100)
		} else {
			out.WriteByte(c)
		}
	}
	return out.String(), symbols
}

// symbol reads GS ( k for QR Code (cn 49): functions 65 model, 67 module size, 69 error correction, 80 store the
// data, 81 print (《ESC/POS Command Reference》).
func (r *escposReader) symbol(f []byte) {
	if len(f) < 2 || f[0] != 49 {
		return
	}
	switch f[1] {
	case 67:
		if len(f) > 2 {
			r.qrSize = int(f[2])
		}
	case 69:
		if len(f) > 2 {
			r.qrEcc = "LMQH"[min(3, int(f[2])%48)]
		}
	case 80:
		if len(f) > 2 {
			r.qrData = append(r.qrData[:0], f[3:]...)
		}
	case 81:
		r.flush(false)
		if len(r.qrData) == 0 {
			return
		}
		v := qrVersion(r.qrEcc, len(r.qrData))
		if v == 0 {
			return
		}
		size := (17 + 4*v) * r.qrSize
		fmt.Fprintf(&r.fields, "QRCODE %d,%d,%c,%d,A,0,\"%s\"\r\n", r.offset(size), r.y, r.qrEcc, min(r.qrSize, 10), tsplQuote(string(r.qrData)))
		r.y += size + 2*r.qrSize
	}
}

// qrBytes is the data capacity of QR Code versions 1 to 40 in byte mode at each error correction level, ISO/IEC
// 18004:2015 table 7, levels L, M, Q and H.
var qrBytes = [4][40]int{
	 {17, 32, 53, 78, 106, 134, 154, 192, 230, 271, 321, 367, 425, 458, 520, 586, 644, 718, 792, 858, 929, 1003, 1091, 1171, 1273, 1367, 1465, 1528, 1628, 1732, 1840, 1952, 2068, 2188, 2303, 2431, 2563, 2699, 2809, 2953},
	{14, 26, 42, 62, 84, 106, 122, 152, 180, 213, 251, 287, 331, 362, 412, 450, 504, 560, 624, 666, 711, 779, 857, 911, 997, 1059, 1125, 1190, 1264, 1370, 1452, 1538, 1628, 1722, 1809, 1911, 1989, 2099, 2213, 2331},
	{11, 20, 32, 46, 60, 74, 86, 108, 130, 151, 177, 203, 241, 258, 292, 322, 364, 394, 442, 482, 509, 565, 611, 661, 715, 751, 805, 868, 908, 982, 1030, 1112, 1168, 1228, 1283, 1351, 1423, 1499, 1579, 1663},
	{7, 14, 24, 34, 44, 58, 64, 84, 98, 119, 137, 155, 177, 194, 220, 250, 280, 310, 338, 382, 403, 439, 461, 511, 535, 593, 625, 658, 698, 742, 790, 842, 898, 958, 983, 1051, 1093, 1139, 1219, 1273},
}

func qrVersion(ecc byte, n int) int {
	for v, c := range qrBytes[strings.IndexByte("LMQH", ecc)] {
		if n <= c {
			return v + 1
		}
	}
	return 0
}
