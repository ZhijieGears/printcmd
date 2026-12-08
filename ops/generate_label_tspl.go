package ops

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/ZhijieGears/printcmd/gen"
)

// tsplWriter writes a label in TSPL2; every command is as the TSPL/TSPL2 Programming Manual 3.0 (TSC, 2026) defines
// it, under the command's own heading there. Lines end in CR LF as in the manual's hexadecimal examples.
type tsplWriter struct {
	o     LabelOptions
	label gen.Label
	buf   bytes.Buffer
}

// tsplCell is the cell of the fixed pitch fonts 1 to 8 in dots, width and height (《TSPL/TSPL2 Programming Manual》,
// TEXT).
func tsplCell(font string) ([2]int, bool) {
	switch font {
	case "1":
		return [2]int{8, 12}, true
	case "2":
		return [2]int{12, 20}, true
	case "3":
		return [2]int{16, 24}, true
	case "4":
		return [2]int{24, 32}, true
	case "5":
		return [2]int{32, 48}, true
	case "6":
		return [2]int{14, 19}, true
	case "7":
		return [2]int{21, 27}, true
	case "8":
		return [2]int{14, 25}, true
	}
	return [2]int{}, false
}

func (w *tsplWriter) begin(l gen.Label) {
	w.label = l
	fmt.Fprintf(&w.buf, "SIZE %d dot,%d dot\r\n", l.Width, l.Height)
	switch w.o.Media {
	case gen.LabelRequestMediaMark:
		fmt.Fprintf(&w.buf, "BLINE %d dot,0 dot\r\n", w.o.Gap)
	case gen.LabelRequestMediaContinuous:
		w.buf.WriteString("GAP 0,0\r\n")
	case gen.LabelRequestMediaGap:
		fmt.Fprintf(&w.buf, "GAP %d dot,0 dot\r\n", w.o.Gap)
	}
	fmt.Fprintf(&w.buf, "CODEPAGE %s\r\nCLS\r\n", w.o.codepage)
}

func (w *tsplWriter) end(l gen.Label) []byte {
	fmt.Fprintf(&w.buf, "PRINT %d\r\n", l.Copies.Or(1))
	return w.buf.Bytes()
}

func (w *tsplWriter) element(p *Problems, i int, e gen.LabelElement) {
	r := rotationOf(e)
	switch e.Type {
	case gen.LabelElementTypeText:
		w.text(p, i, e, r)
	case gen.LabelElementTypeBarcode:
		w.barcode(p, i, e, r)
	case gen.LabelElementTypeQr:
		// QRCODE x,y,ECC level,cell width (1 to 10),mode A (automatic),rotation,"content" (《TSPL/TSPL2 Programming Manual》).
		if moduleOf(e) > 10 {
			p.add(ProblemUnsupported, i, "module")
			return
		}
		fmt.Fprintf(&w.buf, "QRCODE %d,%d,%s,%d,A,%d,\"%s\"\r\n", e.X, e.Y, e.Ecc.Or(gen.LabelElementEccM), moduleOf(e), r, tsplQuote(e.Data.Value))
	case gen.LabelElementTypeDatamatrix:
		// DMATRIX x,y,width,height (the area it may take, here the rest of the label),x# module size,r# rotation (《TSPL/TSPL2 Programming Manual》).
		fmt.Fprintf(&w.buf, "DMATRIX %d,%d,%d,%d,x%d,r%d,\"%s\"\r\n", e.X, e.Y, w.label.Width-e.X, w.label.Height-e.Y, moduleOf(e), r, tsplQuote(e.Data.Value))
	case gen.LabelElementTypePdf417:
		// PDF417 x,y,width,height (expected area),rotate,options W module width (2 to 9), H row height (4 to 99),
		// E error correction level, C columns (《TSPL/TSPL2 Programming Manual》).
		m := moduleOf(e)
		if m < 2 || m > 9 || (e.Height.Set && (e.Height.Value < 4 || e.Height.Value > 99)) {
			p.add(ProblemUnsupported, i, "module")
			return
		}
		opts := fmt.Sprintf(",W%d", m)
		if e.Height.Set {
			opts += fmt.Sprintf(",H%d", e.Height.Value)
		}
		if e.Security.Set {
			opts += fmt.Sprintf(",E%d", e.Security.Value)
		}
		if e.Columns.Set {
			opts += fmt.Sprintf(",C%d", e.Columns.Value)
		}
		fmt.Fprintf(&w.buf, "PDF417 %d,%d,%d,%d,%d%s,\"%s\"\r\n", e.X, e.Y, w.label.Width-e.X, w.label.Height-e.Y, r, opts, tsplQuote(e.Data.Value))
	case gen.LabelElementTypeBox:
		// BOX x,y,x_end,y_end,line thickness; a box thicker than half its side is a filled BAR (《TSPL/TSPL2 Programming Manual》).
		t := thicknessOf(e)
		if 2*t >= min(e.Width.Value, e.Height.Value) {
			fmt.Fprintf(&w.buf, "BAR %d,%d,%d,%d\r\n", e.X, e.Y, e.Width.Value, e.Height.Value)
			return
		}
		fmt.Fprintf(&w.buf, "BOX %d,%d,%d,%d,%d\r\n", e.X, e.Y, e.X+e.Width.Value, e.Y+e.Height.Value, t)
	case gen.LabelElementTypeLine:
		t := thicknessOf(e)
		x0, y0, x1, y1 := e.X, e.Y, e.X2.Value, e.Y2.Value
		if x0 == x1 || y0 == y1 {
			// BAR x,y,width,height (《TSPL/TSPL2 Programming Manual》).
			fmt.Fprintf(&w.buf, "BAR %d,%d,%d,%d\r\n", min(x0, x1), min(y0, y1), max(max(x0, x1)-min(x0, x1), t), max(max(y0, y1)-min(y0, y1), t))
			return
		}
		fmt.Fprintf(&w.buf, "DIAGONAL %d,%d,%d,%d,%d\r\n", x0, y0, x1, y1, t)
	case gen.LabelElementTypeEllipse:
		fmt.Fprintf(&w.buf, "ELLIPSE %d,%d,%d,%d,%d\r\n", e.X, e.Y, e.Width.Value, e.Height.Value, thicknessOf(e))
	case gen.LabelElementTypeImage:
		// BITMAP x,y,width in bytes,height,mode 0 (overwrite),data: a 0 bit prints (《TSPL/TSPL2 Programming Manual》).
		m, ok := labelImage(p, i, e, w.label)
		if !ok {
			return
		}
		fmt.Fprintf(&w.buf, "BITMAP %d,%d,%d,%d,0,", e.X, e.Y, m.Stride, m.Height)
		for _, b := range m.Bits {
			w.buf.WriteByte(^b)
		}
		w.buf.WriteString("\r\n")
	}
}

// tsplSize gives the font size parameters of TEXT and BLOCK: the height and width in points for the scalable fonts
// ("0" and *.TTF, 1 point = 1/72 inch), otherwise multipliers 1 to 10 of the font's cell (a font other than 1 to 8
// counts as 24 dots high, the cell of the Asian fonts) (《TSPL/TSPL2 Programming Manual》).
func (w *tsplWriter) tsplSize(font string, h, wd int) (string, string) {
	if font == "0" || strings.HasSuffix(strings.ToUpper(font), ".TTF") {
		pt := func(d int) string { return fmt.Sprint(int(math.Round(float64(d) * 72 / float64(w.o.Dpi)))) }
		return pt(wd), pt(h)
	}
	cell, ok := tsplCell(font)
	if !ok {
		cell = [2]int{24, 24}
	}
	mult := func(d, c int) string { return fmt.Sprint(min(10, max(1, int(math.Round(float64(d)/float64(c)))))) }
	return mult(wd, cell[0]), mult(h, cell[1])
}

func (w *tsplWriter) text(p *Problems, i int, e gen.LabelElement, r int) {
	given := e.Font.Or("")
	data, ok := encodeText(p, i, e.Text.Value, given, w.o.Charset, w.o.Replace, false)
	if !ok {
		return
	}
	font := given
	if font == "" {
		font = "0"
	}
	h := e.Height.Value
	wd := e.Width.Or(h)
	if c, fixed := tsplCell(font); fixed && !e.Width.Set {
		wd = h * c[0] / c[1]
	}
	xm, ym := w.tsplSize(font, h, wd)
	content := tsplQuote(string(data))
	if e.BlockWidth.Set {
		// BLOCK x,y,width,height,"font",rotation,x-mul,y-mul,space,align (1 left, 2 center, 3 right),"content" (《TSPL/TSPL2 Programming Manual》).
		align := map[gen.Align]int{gen.AlignLeft: 1, gen.AlignCenter: 2, gen.AlignRight: 3}[e.Align.Or(gen.AlignLeft)]
		lines := e.MaxLines.Or(1)
		space := e.LineSpacing.Or(0)
		fmt.Fprintf(&w.buf, "BLOCK %d,%d,%d,%d,\"%s\",%d,%s,%s,%d,%d,\"%s\"\r\n", e.X, e.Y, e.BlockWidth.Value, lines*h+(lines-1)*space, font, r, xm, ym, space, align, content)
		return
	}
	fmt.Fprintf(&w.buf, "TEXT %d,%d,\"%s\",%d,%s,%s,\"%s\"\r\n", e.X, e.Y, font, r, xm, ym, content)
}

func (w *tsplWriter) barcode(p *Problems, i int, e gen.LabelElement, r int) {
	data, ok := barData(p, i, e)
	if !ok {
		return
	}
	code := map[Symbology]string{Code128: "128", GS1128: "128M", EAN13: "EAN13", EAN8: "EAN8", UPCA: "UPCA", Code39: "39", ITF: "25", Code93: "93", Codabar: "CODA"}[Symbology(e.Symbology.Value)]
	s := Symbology(e.Symbology.Value)
	if s == GS1128 {
		// 128M takes control codes as "!" and three digits: !105 starts subset C, !102 is FNC1. FNC1 starts the
		// data and follows each value whose length the AI does not predefine, except the last (GS1 General
		// Specifications 5.4.7.7); a "!" in the data cannot be written.
		if strings.Contains(data, "!") {
			p.add(ProblemData, i, data)
			return
		}
		elems, _ := GS1Elements(data)
		var b strings.Builder
		b.WriteString("!105!102")
		for k, el := range elems {
			b.WriteString(el.AI + el.Value)
			if _, fixed := GS1PredefinedLength(el.AI); !fixed && k < len(elems)-1 {
				b.WriteString("!102")
			}
		}
		data = b.String()
	}
	narrow := moduleOf(e)
	wide := narrow
	if s == Code39 || s == ITF || s == Codabar {
		wide = int(math.Round(float64(narrow) * e.Ratio.Or(3)))
	}
	// Human readable 2: below the bars, centred (《TSPL/TSPL2 Programming Manual》).
	hr := 0
	if e.HumanReadable.Or(true) {
		hr = 2
	}
	fmt.Fprintf(&w.buf, "BARCODE %d,%d,\"%s\",%d,%d,%d,%d,%d,\"%s\"\r\n", e.X, e.Y, code, e.Height.Value, hr, r, narrow, wide, tsplQuote(data))
}

// tsplQuote writes a double quote inside a quoted string as \["] (TEXT) (《TSPL/TSPL2 Programming Manual》).
func tsplQuote(s string) string { return strings.ReplaceAll(s, `"`, `\["]`) }
