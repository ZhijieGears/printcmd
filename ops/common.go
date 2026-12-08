package ops

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strconv"
	"unicode"

	"github.com/ZhijieGears/printcmd/gen"
)

type Problems []gen.ItemProblem

func (p *Problems) add(kind gen.ProblemKind, element int, detail string) {
	q := gen.ItemProblem{Problem: kind, Element: gen.NewOptInt(element)}
	if detail != "" {
		q.Detail = gen.NewOptString(detail)
	}
	*p = append(*p, q)
}

func Result(data []byte, p Problems) gen.CommandResult {
	if len(p) > 0 {
		return gen.CommandResult{Valid: false, Problems: p}
	}
	return gen.CommandResult{Valid: true, Problems: []gen.ItemProblem{}, Data: gen.NewOptString(base64.StdEncoding.EncodeToString(data))}
}

// Problem kinds the contract lists (contract/openapi.yaml ProblemKind, x-extensible-enum); kinds_test.go checks them
// against the contract.
const (
	ProblemMissing      gen.ProblemKind = "missing"
	ProblemUnsupported  gen.ProblemKind = "unsupported"
	ProblemFontRequired gen.ProblemKind = "font_required"
	ProblemUnencodable  gen.ProblemKind = "unencodable"
	ProblemScript       gen.ProblemKind = "script"
	ProblemData         gen.ProblemKind = "data"
	ProblemImage        gen.ProblemKind = "image"
	ProblemPixels       gen.ProblemKind = "pixels"
	ProblemUnreadable   gen.ProblemKind = "unreadable"
)

// rightToLeft tells whether a character belongs to a script written right to left (Unicode Standard Annex #9
// strong R and AL characters) (https://www.unicode.org/reports/tr9/).
func rightToLeft(r rune) bool {
	return unicode.In(r, unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko, unicode.Samaritan, unicode.Mandaic, unicode.Adlam)
}

// builtInScript tells whether the printers' built-in fonts hold a character: Latin, Greek and Cyrillic letters and the
// characters of no particular script (Unicode Standard Annex #24 Common and Inherited) (https://www.unicode.org/reports/tr24/).
func builtInScript(r rune) bool {
	return unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Common, unicode.Inherited)
}

type Bitmap struct {
	Width, Height, Stride int
	Bits                  []byte
}

// maxPixels bounds a decoded image (contract/openapi.yaml ProblemKind pixels).
const maxPixels = 33554432

func MonoImage(b64 string, threshold int) (*Bitmap, gen.ProblemKind) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, ProblemImage
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width == 0 || cfg.Height == 0 {
		return nil, ProblemImage
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, ProblemPixels
	}
	var img image.Image
	if format == "png" {
		img, err = png.Decode(bytes.NewReader(raw))
	} else {
		img, err = jpeg.Decode(bytes.NewReader(raw))
	}
	if err != nil {
		return nil, ProblemImage
	}
	b := img.Bounds()
	m := &Bitmap{Width: b.Dx(), Height: b.Dy(), Stride: (b.Dx() + 7) / 8}
	m.Bits = make([]byte, m.Stride*m.Height)
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			if luminance(img.At(b.Min.X+x, b.Min.Y+y)) < threshold {
				m.Bits[y*m.Stride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	return m, ""
}

// luminance is the ITU-R BT.601 luma of a colour composited over white, 0 to 255.
func luminance(c color.Color) int {
	r, g, b, a := c.RGBA()
	white := 0xFFFF - a
	r, g, b = r+white, g+white, b+white
	return int((299*r + 587*g + 114*b) / 1000 >> 8)
}

func itoa(n int) string { return strconv.Itoa(n) }

type RequestError struct{ Detail string }

func (e *RequestError) Error() string { return e.Detail }
