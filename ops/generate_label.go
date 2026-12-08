package ops

import (
	"fmt"
	"slices"

	"github.com/ZhijieGears/printcmd/gen"
)

type LabelOptions struct {
	Language gen.LabelRequestLanguage
	Dpi      int
	Charset  Charset
	Media    gen.LabelRequestMedia
	Gap      int
	Replace  bool
	asianEPL bool
	codepage string
}

// languageEncodings are the encodings each language takes and how its commands name them (contract/openapi.yaml
// Encoding): ZPL II ^CI28 (《ZPL II Programming Guide》, ^CI), the CODEPAGE table of 《TSPL/TSPL2 Programming Manual》
// 3.0 and the I command table of 《EPL2 Programming Guide》 with its Asian double-byte sets (Asian Character Sets),
// which take no I command. The first encoding of each language is its default.
var languageEncodings = []struct {
	lang  gen.LabelRequestLanguage
	codes []encodingCode
}{
	{gen.LabelRequestLanguageZpl, []encodingCode{{gen.EncodingUtf8, "28"}}},
	{gen.LabelRequestLanguageTspl, []encodingCode{
		{gen.EncodingUtf8, "UTF-8"},
		{gen.EncodingCp437, "437"},
		{gen.EncodingCp737, "737"},
		{gen.EncodingCp850, "850"},
		{gen.EncodingCp852, "852"},
		{gen.EncodingCp855, "855"},
		{gen.EncodingCp857, "857"},
		{gen.EncodingCp860, "860"},
		{gen.EncodingCp861, "861"},
		{gen.EncodingCp862, "862"},
		{gen.EncodingCp863, "863"},
		{gen.EncodingCp864, "864"},
		{gen.EncodingCp865, "865"},
		{gen.EncodingCp866, "866"},
		{gen.EncodingCp869, "869"},
		{gen.EncodingWindows1250, "1250"},
		{gen.EncodingWindows1251, "1251"},
		{gen.EncodingWindows1252, "1252"},
		{gen.EncodingWindows1253, "1253"},
		{gen.EncodingWindows1254, "1254"},
		{gen.EncodingWindows1255, "1255"},
		{gen.EncodingWindows1256, "1256"},
		{gen.EncodingWindows1257, "1257"},
		{gen.EncodingWindows1258, "1258"},
		{gen.EncodingIso88591, "8859-1"},
		{gen.EncodingIso88592, "8859-2"},
		{gen.EncodingIso88593, "8859-3"},
		{gen.EncodingIso88594, "8859-4"},
		{gen.EncodingIso88595, "8859-5"},
		{gen.EncodingIso88596, "8859-6"},
		{gen.EncodingIso88597, "8859-7"},
		{gen.EncodingIso88598, "8859-8"},
		{gen.EncodingIso88599, "8859-9"},
		{gen.EncodingIso885910, "8859-10"},
		{gen.EncodingIso885915, "8859-15"},
		{gen.EncodingShiftJis, "932"},
		{gen.EncodingGbk, "936"},
		{gen.EncodingEucKr, "949"},
		{gen.EncodingBig5, "950"},
	}},
	{gen.LabelRequestLanguageEpl, []encodingCode{
		{gen.EncodingCp437, "0"},
		{gen.EncodingCp850, "1"},
		{gen.EncodingCp852, "2"},
		{gen.EncodingCp860, "3"},
		{gen.EncodingCp863, "4"},
		{gen.EncodingCp865, "5"},
		{gen.EncodingCp857, "6"},
		{gen.EncodingCp861, "7"},
		{gen.EncodingCp862, "8"},
		{gen.EncodingCp855, "9"},
		{gen.EncodingCp866, "10"},
		{gen.EncodingCp737, "11"},
		{gen.EncodingCp869, "13"},
		{gen.EncodingWindows1252, "A"},
		{gen.EncodingWindows1250, "B"},
		{gen.EncodingWindows1251, "C"},
		{gen.EncodingWindows1253, "D"},
		{gen.EncodingWindows1254, "E"},
		{gen.EncodingWindows1255, "F"},
		{gen.EncodingGbk, ""},
		{gen.EncodingBig5, ""},
		{gen.EncodingShiftJis, ""},
		{gen.EncodingEucKr, ""},
	}},
}

type encodingCode struct {
	e    gen.Encoding
	code string
}

func codesOf(lang gen.LabelRequestLanguage) []encodingCode {
	for _, l := range languageEncodings {
		if l.lang == lang {
			return l.codes
		}
	}
	return nil
}

func encodingCodeOf(lang gen.LabelRequestLanguage, e gen.Encoding) (string, bool) {
	for _, c := range codesOf(lang) {
		if c.e == e {
			return c.code, true
		}
	}
	return "", false
}

func LabelOptionsOf(req *gen.LabelRequest) (LabelOptions, error) {
	o := LabelOptions{Language: req.Language, Dpi: int(req.Dpi.Or(gen.Dpi203)), Media: req.Media.Or(gen.LabelRequestMediaGap)}
	codes := codesOf(req.Language)
	if len(codes) == 0 {
		return o, &RequestError{Detail: fmt.Sprintf("language %s", req.Language)}
	}
	enc := req.Encoding.Or(codes[0].e)
	code, ok := encodingCodeOf(req.Language, enc)
	if !ok {
		return o, &RequestError{Detail: fmt.Sprintf("language %s does not take encoding %s", req.Language, enc)}
	}
	o.Charset = CharsetOf(enc)
	o.codepage = code
	o.asianEPL = req.Language == gen.LabelRequestLanguageEpl && code == ""
	o.Gap = req.Gap.Or(DotsPerMM(o.Dpi) * 3)
	o.Replace = req.Unencodable.Or(gen.UnencodableReject) == gen.UnencodableReplace
	return o, nil
}

// DotsPerMM is the printers' resolution in dots per millimetre: 8, 12 and 24 at 203, 300 and 600 dpi (TSPL/TSPL2
// Programming Manual 3.0, SIZE; ZPL II Programming Guide, ^MU).
func DotsPerMM(dpi int) int {
	switch dpi {
	case 300:
		return 12
	case 600:
		return 24
	}
	return 8
}

func GenerateLabel(o LabelOptions, l gen.Label) gen.CommandResult {
	var w labelWriter
	switch o.Language {
	case gen.LabelRequestLanguageTspl:
		w = &tsplWriter{o: o}
	case gen.LabelRequestLanguageEpl:
		w = &eplWriter{o: o}
	case gen.LabelRequestLanguageZpl:
		w = &zplWriter{o: o}
	}
	var p Problems
	w.begin(l)
	for i, e := range l.Elements {
		before := len(p)
		checkElement(&p, i, e)
		if len(p) > before {
			continue
		}
		w.element(&p, i, e)
	}
	return Result(w.end(l), p)
}

type labelWriter interface {
	begin(l gen.Label)
	element(p *Problems, i int, e gen.LabelElement)
	end(l gen.Label) []byte
}

func checkElement(p *Problems, i int, e gen.LabelElement) {
	need := map[gen.LabelElementType][]string{
		gen.LabelElementTypeText:       {"text", "height"},
		gen.LabelElementTypeBarcode:    {"symbology", "data", "height"},
		gen.LabelElementTypeQr:         {"data"},
		gen.LabelElementTypeDatamatrix: {"data"},
		gen.LabelElementTypePdf417:     {"data"},
		gen.LabelElementTypeBox:        {"width", "height"},
		gen.LabelElementTypeLine:       {"x2", "y2"},
		gen.LabelElementTypeEllipse:    {"width", "height"},
		gen.LabelElementTypeImage:      {"image"},
	}[e.Type]
	has := map[string]bool{
		"text": e.Text.Set && e.Text.Value != "", "height": e.Height.Set, "width": e.Width.Set,
		"symbology": e.Symbology.Set, "data": e.Data.Set && e.Data.Value != "", "x2": e.X2.Set, "y2": e.Y2.Set,
		"image": e.Image.Set,
	}
	for _, f := range need {
		if !has[f] {
			p.add(ProblemMissing, i, f)
		}
	}
}

func encodeText(p *Problems, i int, text string, font string, c Charset, replace, fontless bool) ([]byte, bool) {
	ok := true
	for _, r := range text {
		if rightToLeft(r) {
			p.add(ProblemScript, i, string(r))
			return nil, false
		}
	}
	if font == "" && !fontless {
		if j := slices.IndexFunc([]rune(text), func(r rune) bool { return !builtInScript(r) }); j >= 0 {
			p.add(ProblemFontRequired, i, string([]rune(text)[j]))
			return nil, false
		}
	}
	out := make([]byte, 0, len(text))
	for _, r := range text {
		var has bool
		if out, has = c.Rune(out, r); !has {
			if !replace {
				p.add(ProblemUnencodable, i, string(r))
				ok = false
				continue
			}
			out = append(out, '?')
		}
	}
	return out, ok
}

func rotationOf(e gen.LabelElement) int { return int(e.Rotation.Or(gen.Rotation0)) }

func moduleOf(e gen.LabelElement) int {
	if e.Module.Set {
		return e.Module.Value
	}
	if e.Type == gen.LabelElementTypeQr || e.Type == gen.LabelElementTypeDatamatrix {
		return 4
	}
	return 2
}

func thicknessOf(e gen.LabelElement) int { return e.Thickness.Or(1) }

func barData(p *Problems, i int, e gen.LabelElement) (string, bool) {
	d, ok := BarData(Symbology(e.Symbology.Value), e.Data.Value)
	if !ok {
		p.add(ProblemData, i, e.Data.Value)
	}
	return d, ok
}

func labelImage(p *Problems, i int, e gen.LabelElement, l gen.Label) (*Bitmap, bool) {
	m, kind := MonoImage(e.Image.Value, e.Threshold.Or(128))
	if kind != "" {
		p.add(kind, i, "")
		return nil, false
	}
	if e.X+m.Width > l.Width || e.Y+m.Height > l.Height {
		p.add(ProblemPixels, i, fmt.Sprintf("%dx%d", m.Width, m.Height))
		return nil, false
	}
	return m, true
}
