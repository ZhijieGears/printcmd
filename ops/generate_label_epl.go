package ops

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"unicode"

	"golang.org/x/text/width"

	"github.com/ZhijieGears/printcmd/gen"
)

// eplWriter writes a label in EPL2 page mode; every command is as the EPL2 Programming Guide 14245L-003 defines it,
// under the command's own heading there (《EPL2 Programming Guide》).
type eplWriter struct {
	o     LabelOptions
	label gen.Label
	buf   bytes.Buffer
}

// eplCell is the cell of fonts 1 to 5 and the Asian fonts 8 and 9 in dots, width and height, at 203 and at 300 dpi
// (《EPL2 Programming Guide》, A, p4); 600 dpi printers take the 300 dpi fonts.
func eplCell(font string, dpi300 bool) ([2]int, bool) {
	k := 0
	if dpi300 {
		k = 1
	}
	switch font {
	case "1":
		return [2][2]int{{8, 12}, {12, 20}}[k], true
	case "2":
		return [2][2]int{{10, 16}, {16, 28}}[k], true
	case "3":
		return [2][2]int{{12, 20}, {20, 36}}[k], true
	case "4":
		return [2][2]int{{14, 24}, {24, 44}}[k], true
	case "5":
		return [2][2]int{{32, 48}, {48, 80}}[k], true
	case "8", "9":
		return [2][2]int{{24, 24}, {36, 36}}[k], true
	}
	return [2]int{}, false
}

// eplHorizontal are the horizontal multipliers A takes (p5: 1 to 6 and 8) (《EPL2 Programming Guide》).
var eplHorizontal = []int{1, 2, 3, 4, 5, 6, 8}

func (w *eplWriter) begin(l gen.Label) {
	w.label = l
	// A line feed first ends any command left open, then N clears the image buffer (《EPL2 Programming Guide》).
	fmt.Fprintf(&w.buf, "\nN\nq%d\n", l.Width)
	switch w.o.Media {
	case gen.LabelRequestMediaMark:
		fmt.Fprintf(&w.buf, "Q%d,B%d,0\n", l.Height, w.o.Gap)
	case gen.LabelRequestMediaContinuous:
		fmt.Fprintf(&w.buf, "Q%d,0\n", l.Height)
	case gen.LabelRequestMediaGap:
		fmt.Fprintf(&w.buf, "Q%d,%d\n", l.Height, w.o.Gap)
	}
	if !w.o.asianEPL {
		fmt.Fprintf(&w.buf, "I8,%s,001\n", w.o.codepage)
	}
}

func (w *eplWriter) end(l gen.Label) []byte {
	fmt.Fprintf(&w.buf, "P%d\n", l.Copies.Or(1))
	return w.buf.Bytes()
}

func (w *eplWriter) element(p *Problems, i int, e gen.LabelElement) {
	r := rotationOf(e) / 90
	switch e.Type {
	case gen.LabelElementTypeText:
		w.text(p, i, e, r)
	case gen.LabelElementTypeBarcode:
		w.barcode(p, i, e, r)
	case gen.LabelElementTypeQr:
		// b x,y,Q: QR Code on the Japanese printer models; m2 model 2, s scale, e error correction (《EPL2 Programming Guide》).
		if r != 0 {
			p.add(ProblemUnsupported, i, "rotation")
			return
		}
		fmt.Fprintf(&w.buf, "b%d,%d,Q,m2,s%d,e%s,\"%s\"\n", e.X, e.Y, moduleOf(e), e.Ecc.Or(gen.LabelElementEccM), eplQuote(e.Data.Value))
	case gen.LabelElementTypeDatamatrix:
		// b x,y,D: Data Matrix ECC 200, h the module size (《EPL2 Programming Guide》).
		if r != 0 {
			p.add(ProblemUnsupported, i, "rotation")
			return
		}
		fmt.Fprintf(&w.buf, "b%d,%d,D,h%d,\"%s\"\n", e.X, e.Y, moduleOf(e), eplQuote(e.Data.Value))
	case gen.LabelElementTypePdf417:
		// b x,y,P,maximum width,maximum height,f0 (origin at the upper left corner),x module width 2 to 9,y bar
		// height 4 to 99,s error correction level 1 to 8 (《EPL2 Programming Guide》).
		m := moduleOf(e)
		switch {
		case r != 0:
			p.add(ProblemUnsupported, i, "rotation")
			return
		case e.Columns.Set:
			p.add(ProblemUnsupported, i, "columns")
			return
		case m < 2 || m > 9 || (e.Height.Set && (e.Height.Value < 4 || e.Height.Value > 99)) || (e.Security.Set && e.Security.Value < 1):
			p.add(ProblemUnsupported, i, "module")
			return
		}
		opts := fmt.Sprintf(",f0,x%d", m)
		if e.Height.Set {
			opts += fmt.Sprintf(",y%d", e.Height.Value)
		}
		if e.Security.Set {
			opts += fmt.Sprintf(",s%d", e.Security.Value)
		}
		fmt.Fprintf(&w.buf, "b%d,%d,P,%d,%d%s,\"%s\"\n", e.X, e.Y, w.label.Width-e.X, w.label.Height-e.Y, opts, eplQuote(e.Data.Value))
	case gen.LabelElementTypeBox:
		// X x,y,thickness,x end,y end; a box thicker than half its side is a filled LO (《EPL2 Programming Guide》).
		t := thicknessOf(e)
		if 2*t >= min(e.Width.Value, e.Height.Value) {
			fmt.Fprintf(&w.buf, "LO%d,%d,%d,%d\n", e.X, e.Y, e.Width.Value, e.Height.Value)
			return
		}
		fmt.Fprintf(&w.buf, "X%d,%d,%d,%d,%d\n", e.X, e.Y, t, e.X+e.Width.Value, e.Y+e.Height.Value)
	case gen.LabelElementTypeLine:
		t := thicknessOf(e)
		x0, y0, x1, y1 := e.X, e.Y, e.X2.Value, e.Y2.Value
		if x0 == x1 || y0 == y1 {
			// LO x,y,horizontal length,vertical length (《EPL2 Programming Guide》).
			fmt.Fprintf(&w.buf, "LO%d,%d,%d,%d\n", min(x0, x1), min(y0, y1), max(max(x0, x1)-min(x0, x1), t), max(max(y0, y1)-min(y0, y1), t))
			return
		}
		// LS x,y,thickness,x end,y end (《EPL2 Programming Guide》).
		fmt.Fprintf(&w.buf, "LS%d,%d,%d,%d,%d\n", x0, y0, t, x1, y1)
	case gen.LabelElementTypeEllipse:
		p.add(ProblemUnsupported, i, "ellipse")
	case gen.LabelElementTypeImage:
		// GW x,y,width in bytes,length,data: a 0 bit prints (《EPL2 Programming Guide》).
		m, ok := labelImage(p, i, e, w.label)
		if !ok {
			return
		}
		fmt.Fprintf(&w.buf, "GW%d,%d,%d,%d,", e.X, e.Y, m.Stride, m.Height)
		for _, b := range m.Bits {
			w.buf.WriteByte(^b)
		}
		w.buf.WriteString("\n")
	}
}

// eplFont picks the font and multipliers for text of a cell height (and width): the given font, the Asian font 8 for
// the Asian encodings, otherwise the font of 1 to 5 whose cell needs the smallest vertical multiplier to come
// closest to the height (《EPL2 Programming Guide》).
func (w *eplWriter) eplFont(given string, h, wd int, wSet bool) (font string, hm, vm int) {
	near := func(d, c int) int { return max(1, int(math.Round(float64(d)/float64(c)))) }
	font = given
	switch {
	case font == "" && w.o.asianEPL:
		font = "8"
	case font == "":
		best, bestV := math.MaxInt, 0
		for _, f := range []string{"1", "2", "3", "4", "5"} {
			c, _ := eplCell(f, w.o.Dpi >= 300)
			v := min(9, near(h, c[1]))
			if d := abs(c[1]*v - h); d < best || (d == best && v < bestV) {
				best, bestV, font = d, v, f
			}
		}
	}
	c, ok := eplCell(font, w.o.Dpi >= 300)
	if !ok {
		c = [2]int{h, h}
	}
	vm = min(9, near(h, c[1]))
	target := c[0] * vm
	if wSet {
		target = wd
	}
	hm = 1
	for _, m := range eplHorizontal {
		if abs(c[0]*m-target) < abs(c[0]*hm-target) {
			hm = m
		}
	}
	return font, hm, vm
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (w *eplWriter) text(p *Problems, i int, e gen.LabelElement, r int) {
	given := e.Font.Or("")
	font, hm, vm := w.eplFont(given, e.Height.Value, e.Width.Or(0), e.Width.Set)
	if !e.BlockWidth.Set {
		data, ok := encodeText(p, i, e.Text.Value, given, w.o.Charset, w.o.Replace, w.o.asianEPL)
		if !ok {
			return
		}
		fmt.Fprintf(&w.buf, "A%d,%d,%d,%s,%d,%d,N,\"%s\"\n", e.X, e.Y, r, font, hm, vm, eplQuote(string(data)))
		return
	}
	// EPL2 has no text block: the text is wrapped here, one A command a line, with the fixed pitch of the font
	// (a wide character takes a double-byte cell, the others half of it, on the Asian fonts) (《EPL2 Programming Guide》).
	if r != 0 {
		p.add(ProblemUnsupported, i, "rotation")
		return
	}
	c, known := eplCell(font, w.o.Dpi >= 300)
	if !known {
		p.add(ProblemUnsupported, i, "block_width")
		return
	}
	cellW := func(ch rune) int {
		if font == "8" || font == "9" {
			if wide(ch) {
				return c[0] * hm
			}
			return c[0] * hm / 2
		}
		return c[0] * hm
	}
	lines := wrap(e.Text.Value, e.BlockWidth.Value, cellW)
	if n := e.MaxLines.Or(1); len(lines) > n {
		lines = lines[:n]
	}
	y := e.Y
	for _, line := range lines {
		data, ok := encodeText(p, i, line, given, w.o.Charset, w.o.Replace, w.o.asianEPL)
		if !ok {
			return
		}
		lw := 0
		for _, ch := range line {
			lw += cellW(ch)
		}
		x := e.X + alignOffset(e.Align.Or(gen.AlignLeft), e.BlockWidth.Value-lw)
		fmt.Fprintf(&w.buf, "A%d,%d,0,%s,%d,%d,N,\"%s\"\n", x, y, font, hm, vm, eplQuote(string(data)))
		y += c[1]*vm + e.LineSpacing.Or(0)
	}
}

func (w *eplWriter) barcode(p *Problems, i int, e gen.LabelElement, r int) {
	s := Symbology(e.Symbology.Value)
	if s == GS1128 {
		// The guide names UCC/EAN 128 (1E) without saying how its data is written (《EPL2 Programming Guide》).
		p.add(ProblemUnsupported, i, string(s))
		return
	}
	data, ok := barData(p, i, e)
	if !ok {
		return
	}
	code := map[Symbology]string{Code128: "1", EAN13: "E30", EAN8: "E80", UPCA: "UA0", Code39: "3", ITF: "2", Code93: "9", Codabar: "K"}[s]
	narrow := moduleOf(e)
	wide := max(2, narrow)
	if s == Code39 || s == ITF || s == Codabar {
		wide = int(math.Round(float64(narrow) * e.Ratio.Or(3)))
	}
	if (s == EAN13 || s == EAN8 || s == UPCA) && (narrow < 2 || narrow > 4) {
		// The EAN and UPC narrow bar is 2 to 4 dots (《EPL2 Programming Guide》, B, table 1).
		p.add(ProblemUnsupported, i, "module")
		return
	}
	hr := "N"
	if e.HumanReadable.Or(true) {
		hr = "B"
	}
	fmt.Fprintf(&w.buf, "B%d,%d,%d,%s,%d,%d,%d,%s,\"%s\"\n", e.X, e.Y, r, code, narrow, wide, e.Height.Value, hr, eplQuote(data))
}

// eplQuote writes \ and " inside a quoted field with a backslash before them (A, DATA) (《EPL2 Programming Guide》).
func eplQuote(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// wide tells whether a character takes two columns: East Asian Wide and Fullwidth (Unicode Standard Annex #11) (https://www.unicode.org/reports/tr11/).
func wide(r rune) bool {
	k := width.LookupRune(r).Kind()
	return k == width.EastAsianWide || k == width.EastAsianFullwidth
}

func wrap(text string, limit int, advance func(rune) int) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		runes := []rune(para)
		for len(runes) > 0 {
			n, used, lastSpace := 0, 0, -1
			for n < len(runes) && used+advance(runes[n]) <= limit {
				if unicode.IsSpace(runes[n]) {
					lastSpace = n
				}
				used += advance(runes[n])
				n++
			}
			switch {
			case n == len(runes):
			case n == 0:
				n = 1
			case lastSpace > 0 && !wide(runes[n]):
				n = lastSpace
			}
			lines = append(lines, strings.TrimRight(string(runes[:n]), " "))
			runes = runes[n:]
			for len(runes) > 0 && runes[0] == ' ' {
				runes = runes[1:]
			}
		}
		if len(para) == 0 {
			lines = append(lines, "")
		}
	}
	return lines
}

func alignOffset(a gen.Align, room int) int {
	switch a {
	case gen.AlignCenter:
		return room / 2
	case gen.AlignRight:
		return room
	case gen.AlignLeft:
	}
	return 0
}
