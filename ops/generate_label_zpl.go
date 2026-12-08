package ops

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/ZhijieGears/printcmd/gen"
)

// zplWriter writes a label in ZPL II; every command is as the ZPL II Programming Guide P1134473-06EN (2025) defines
// it, under the command's own heading there.
type zplWriter struct {
	o     LabelOptions
	label gen.Label
	buf   bytes.Buffer
}

// zplOrientation is the field orientation parameter: N, R (90 clockwise), I (180) and B (270) (《ZPL II Programming
// Guide》, ^A).
func zplOrientation(degrees int) string { return string("NRIB"[degrees/90%4]) }

func (w *zplWriter) begin(l gen.Label) {
	w.label = l
	// ^MN: Y web (gap) sensing, M mark sensing, N continuous media (《ZPL II Programming Guide》).
	mn := map[gen.LabelRequestMedia]string{gen.LabelRequestMediaGap: "Y", gen.LabelRequestMediaMark: "M", gen.LabelRequestMediaContinuous: "N"}[w.o.Media]
	fmt.Fprintf(&w.buf, "^XA\n^CI28\n^PW%d\n^LL%d\n^MN%s\n", l.Width, l.Height, mn)
}

func (w *zplWriter) end(l gen.Label) []byte {
	fmt.Fprintf(&w.buf, "^PQ%d\n^XZ\n", l.Copies.Or(1))
	return w.buf.Bytes()
}

func (w *zplWriter) element(p *Problems, i int, e gen.LabelElement) {
	o := zplOrientation(rotationOf(e))
	switch e.Type {
	case gen.LabelElementTypeText:
		w.text(p, i, e, o)
	case gen.LabelElementTypeBarcode:
		w.barcode(p, i, e, o)
	case gen.LabelElementTypeQr:
		// ^BQ: the orientation is always normal (《ZPL II Programming Guide》).
		if o != "N" {
			p.add(ProblemUnsupported, i, "rotation")
			return
		}
		ecc := string(e.Ecc.Or(gen.LabelElementEccM))
		data := e.Data.Value
		mode := ecc + "A,"
		if !ascii(data) {
			// Automatic input cannot hold the bytes 0x80 to 0x9F and 0xE0 to 0xFF; manual byte mode with the count (《ZPL II Programming Guide》).
			mode = fmt.Sprintf("%sM,B%04d", ecc, len(data))
		}
		fmt.Fprintf(&w.buf, "^FO%d,%d^BQN,2,%d,%s%s^FD%s%s^FS\n", e.X, e.Y, moduleOf(e), ecc, zplFH(data), mode, zplEscape(data))
	case gen.LabelElementTypeDatamatrix:
		data := e.Data.Value
		esc := ""
		if strings.ContainsRune(data, '~') {
			// g, the escape character of quality 200 (default "~"), moved to a character the data does not have (《ZPL II Programming Guide》).
			for _, c := range "`|{}" {
				if !strings.ContainsRune(data, c) {
					esc = ",,,," + string(c)
					break
				}
			}
		}
		fmt.Fprintf(&w.buf, "^FO%d,%d^BX%s,%d,200%s%s^FD%s^FS\n", e.X, e.Y, o, moduleOf(e), esc, zplFH(data), zplEscape(data))
	case gen.LabelElementTypePdf417:
		params := []string{o, optInt(e.Height), optInt(e.Security), optInt(e.Columns)}
		fmt.Fprintf(&w.buf, "^BY%d\n^FO%d,%d^B7%s%s^FD%s^FS\n", moduleOf(e), e.X, e.Y, strings.TrimRight(strings.Join(params, ","), ","), zplFH(e.Data.Value), zplEscape(e.Data.Value))
	case gen.LabelElementTypeBox:
		fmt.Fprintf(&w.buf, "^FO%d,%d^GB%d,%d,%d,B,0^FS\n", e.X, e.Y, e.Width.Value, e.Height.Value, min(thicknessOf(e), e.Width.Value, e.Height.Value))
	case gen.LabelElementTypeLine:
		w.line(e)
	case gen.LabelElementTypeEllipse:
		fmt.Fprintf(&w.buf, "^FO%d,%d^GE%d,%d,%d,B^FS\n", e.X, e.Y, e.Width.Value, e.Height.Value, thicknessOf(e))
	case gen.LabelElementTypeImage:
		// ^GF with format A: the bytes as hexadecimal pairs, a set bit printed (《ZPL II Programming Guide》).
		m, ok := labelImage(p, i, e, w.label)
		if !ok {
			return
		}
		n := len(m.Bits)
		fmt.Fprintf(&w.buf, "^FO%d,%d^GFA,%d,%d,%d,%X^FS\n", e.X, e.Y, n, n, m.Stride, m.Bits)
	}
}

func (w *zplWriter) text(p *Problems, i int, e gen.LabelElement, o string) {
	font := e.Font.Or("")
	data, ok := encodeText(p, i, e.Text.Value, font, w.o.Charset, w.o.Replace, false)
	if !ok {
		return
	}
	h := e.Height.Value
	wd := e.Width.Or(h)
	switch {
	case font == "":
		fmt.Fprintf(&w.buf, "^FO%d,%d^A0%s,%d,%d", e.X, e.Y, o, h, wd)
	case len(font) == 1:
		fmt.Fprintf(&w.buf, "^FO%d,%d^A%s%s,%d,%d", e.X, e.Y, font, o, h, wd)
	default:
		// ^A@: a font stored on the printer, by device and name (《ZPL II Programming Guide》).
		fmt.Fprintf(&w.buf, "^FO%d,%d^A@%s,%d,%d,%s", e.X, e.Y, o, h, wd, font)
	}
	if e.BlockWidth.Set {
		// ^FB: width, maximum lines, extra space between lines, justification L, C or R (《ZPL II Programming Guide》).
		just := map[gen.Align]string{gen.AlignLeft: "L", gen.AlignCenter: "C", gen.AlignRight: "R"}[e.Align.Or(gen.AlignLeft)]
		fmt.Fprintf(&w.buf, "^FB%d,%d,%d,%s,0", e.BlockWidth.Value, e.MaxLines.Or(1), e.LineSpacing.Or(0), just)
	}
	fmt.Fprintf(&w.buf, "%s^FD%s^FS\n", zplFH(string(data)), zplEscape(string(data)))
}

func (w *zplWriter) barcode(p *Problems, i int, e gen.LabelElement, o string) {
	data, ok := barData(p, i, e)
	if !ok {
		return
	}
	hr := "N"
	if e.HumanReadable.Or(true) {
		hr = "Y"
	}
	h := e.Height.Value
	var cmd string
	switch Symbology(e.Symbology.Value) { //nolint:exhaustive // barData passes only the symbologies of the contract, every one a case
	case Code128:
		// ^BC mode A: the printer chooses the subsets; ">" starts an invocation code, so a ">" is written ">0" (《ZPL II Programming Guide》).
		cmd = fmt.Sprintf("^BC%s,%d,%s,N,N,A", o, h, hr)
		data = strings.ReplaceAll(data, ">", ">0")
	case GS1128:
		// ^BC mode D: GS1 data with the AIs in brackets; the printer adds FNC1 and strips the brackets (《ZPL II Programming Guide》).
		cmd = fmt.Sprintf("^BC%s,%d,%s,N,N,D", o, h, hr)
	case EAN13:
		cmd = fmt.Sprintf("^BE%s,%d,%s,N", o, h, hr)
	case EAN8:
		cmd = fmt.Sprintf("^B8%s,%d,%s,N", o, h, hr)
	case UPCA:
		cmd = fmt.Sprintf("^BU%s,%d,%s,N,Y", o, h, hr)
	case Code39:
		cmd = fmt.Sprintf("^B3%s,N,%d,%s,N", o, h, hr)
	case ITF:
		cmd = fmt.Sprintf("^B2%s,%d,%s,N,N", o, h, hr)
	case Code93:
		cmd = fmt.Sprintf("^BA%s,%d,%s,N,N", o, h, hr)
	case Codabar:
		// ^BK: start and stop characters are parameters, the data is what lies between them (《ZPL II Programming Guide》).
		cmd = fmt.Sprintf("^BK%s,N,%d,%s,N,%c,%c", o, h, hr, data[0], data[len(data)-1])
		data = data[1 : len(data)-1]
	}
	fmt.Fprintf(&w.buf, "^BY%d,%s,%d\n^FO%d,%d%s%s^FD%s^FS\n", moduleOf(e), strconv.FormatFloat(e.Ratio.Or(3), 'f', 1, 64), h, e.X, e.Y, cmd, zplFH(data), zplEscape(data))
}

func (w *zplWriter) line(e gen.LabelElement) {
	t := thicknessOf(e)
	x0, y0, x1, y1 := e.X, e.Y, e.X2.Value, e.Y2.Value
	left, top := min(x0, x1), min(y0, y1)
	dx, dy := max(x0, x1)-left, max(y0, y1)-top
	switch {
	case dy == 0 || dx == 0:
		// A horizontal or vertical line is a box as thick as it is wide or high (^GB) (《ZPL II Programming Guide》).
		fmt.Fprintf(&w.buf, "^FO%d,%d^GB%d,%d,%d,B,0^FS\n", left, top, max(dx, t), max(dy, t), t)
	default:
		// ^GD: R leans right ("/", bottom left to top right), L leans left ("\") (《ZPL II Programming Guide》).
		lean := "L"
		if (x1-x0)*(y1-y0) < 0 {
			lean = "R"
		}
		fmt.Fprintf(&w.buf, "^FO%d,%d^GD%d,%d,%d,B,%s^FS\n", left, top, dx, dy, t, lean)
	}
}

// zplFH is ^FH when the field data needs escapes: ^ and ~ start commands, _ is the escape character itself, and
// control characters do not travel in field data (《ZPL II Programming Guide》).
func zplFH(s string) string {
	if strings.ContainsFunc(s, zplEscaped) {
		return "^FH"
	}
	return ""
}

func zplEscaped(r rune) bool { return r == '^' || r == '~' || r == '_' || r < 0x20 || r == 0x7F }

// zplEscape writes the characters zplFH names as _ and two hexadecimal digits (《ZPL II Programming Guide》).
func zplEscape(s string) string {
	if !strings.ContainsFunc(s, zplEscaped) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if zplEscaped(r) {
			fmt.Fprintf(&b, "_%02X", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ascii(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func optInt(v gen.OptInt) string {
	if !v.Set {
		return ""
	}
	return strconv.Itoa(v.Value)
}
