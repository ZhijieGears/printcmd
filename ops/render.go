package ops

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"strconv"

	"github.com/ZhijieGears/printcmd/gen"
	"github.com/ZhijieGears/printcmd/labelize"
)

type RenderOptions struct {
	Language      gen.RenderRequestLanguage
	Dpmm          int
	Width, Height int
	Printer       Printer
}

func RenderOptionsOf(req *gen.RenderRequest) (RenderOptions, error) {
	dpi := int(req.Dpi.Or(gen.Dpi203))
	o := RenderOptions{Language: req.Language, Dpmm: DotsPerMM(dpi), Width: req.Width.Or(dpi * 4), Height: req.Height.Or(dpi * 6)}
	if req.Language == gen.RenderRequestLanguageEscpos {
		o.Width = req.Width.Or(72 * o.Dpmm)
	}
	var err error
	o.Printer, err = PrinterOf(req.CodeTables, req.Multibyte)
	return o, err
}

func Render(ctx context.Context, r *labelize.Renderer, o RenderOptions, value string) (gen.RenderResult, error) {
	fail := gen.RenderResult{Valid: false, Problems: []gen.ItemProblem{{Problem: ProblemUnreadable}}, Pages: []gen.RenderResultPagesItem{}}
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(data) == 0 {
		return fail, nil
	}
	lang := map[gen.RenderRequestLanguage]labelize.Language{
		gen.RenderRequestLanguageZpl: labelize.ZPL, gen.RenderRequestLanguageEpl: labelize.EPL, gen.RenderRequestLanguageTspl: labelize.TSPL,
	}[o.Language]
	if o.Language == gen.RenderRequestLanguageEscpos {
		tspl, ok := EscposToTSPL(data, o.Printer, o.Width, o.Dpmm)
		if !ok {
			return fail, nil
		}
		data, lang = tspl, labelize.TSPL
	}
	width, height := o.Width, o.Height
	if lang == labelize.EPL {
		width, height = eplSize(data, width, height)
	}
	pages, err := r.Render(ctx, lang, data, o.Dpmm, width, height)
	if ctx.Err() != nil {
		return fail, ctx.Err()
	}
	if err != nil || len(pages) == 0 {
		return fail, nil
	}
	out := gen.RenderResult{Valid: true, Problems: []gen.ItemProblem{}}
	for _, p := range pages {
		cfg, err := png.DecodeConfig(bytes.NewReader(p))
		if err != nil {
			return fail, nil
		}
		out.Pages = append(out.Pages, gen.RenderResultPagesItem{Width: cfg.Width, Height: cfg.Height, PNG: base64.StdEncoding.EncodeToString(p)})
	}
	return out, nil
}

// eplSize reads the label width (q) and form length (Q) of EPL2 data, the last of each (EPL2 Programming Guide, q and
// Q); labelize 1.13.0 sizes EPL2 labels only from the caller.
func eplSize(data []byte, width, height int) (int, int) {
	num := func(s []byte) (int, bool) {
		end := bytes.IndexAny(s, ",\r\n")
		if end < 0 {
			end = len(s)
		}
		n, err := strconv.Atoi(string(s[:end]))
		return n, err == nil && n > 0
	}
	for _, line := range bytes.Split(data, []byte("\n")) {
		switch {
		case len(line) > 1 && line[0] == 'q':
			if n, ok := num(line[1:]); ok {
				width = n
			}
		case len(line) > 1 && line[0] == 'Q':
			if n, ok := num(line[1:]); ok {
				height = n
			}
		}
	}
	return width, height
}
