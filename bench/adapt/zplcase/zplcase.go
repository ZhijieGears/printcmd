package zplcase

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"regexp"
	"strconv"

	"github.com/ZhijieGears/printcmd/gen"
)

type Input struct {
	Value         string
	Data          []byte
	Dpmm          int
	Width, Height int
	Request       gen.RenderRequest
}

func Prepare(c map[string]any) Input {
	p, _ := c["params"].(map[string]any)
	value, _ := c["value"].(string)
	req := gen.RenderRequest{Language: gen.RenderRequestLanguageZpl, Values: []string{value}}
	dpi := 203
	if v, ok := p["dpi"]; ok {
		dpi = num(v)
		req.Dpi = gen.NewOptDpi(gen.Dpi(dpi))
	}
	in := Input{Value: value, Request: req, Dpmm: map[int]int{203: 8, 300: 12, 600: 24}[dpi], Width: dpi * 4, Height: dpi * 6}
	if v, ok := p["width"]; ok {
		in.Width = num(v)
		in.Request.Width = gen.NewOptInt(in.Width)
	}
	if v, ok := p["height"]; ok {
		in.Height = num(v)
		in.Request.Height = gen.NewOptInt(in.Height)
	}
	in.Data, _ = base64.StdEncoding.DecodeString(in.Value)
	return in
}

func num(v any) int {
	n, _ := strconv.Atoi(stringOf(v))
	return n
}

func stringOf(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case interface{ String() string }:
		return x.String()
	}
	return ""
}

var pw, ll = regexp.MustCompile(`\^PW(\d+)`), regexp.MustCompile(`\^LL(\d+)`)

// Declared is the label size the data declares with ^PW and ^LL (ZPL II Programming Guide), for candidates that take
// the size only from the caller (《ZPL II Programming Guide》).
func (in Input) Declared() (int, int) {
	w, h := in.Width, in.Height
	if m := pw.FindSubmatch(in.Data); m != nil {
		w, _ = strconv.Atoi(string(m[1]))
	}
	if m := ll.FindSubmatch(in.Data); m != nil {
		h, _ = strconv.Atoi(string(m[1]))
	}
	return w, h
}

func Result(pages [][]byte) gen.RenderResult {
	if len(pages) == 0 {
		return gen.RenderResult{Valid: false, Problems: []gen.ItemProblem{{Problem: "unreadable"}}, Pages: []gen.RenderResultPagesItem{}}
	}
	out := gen.RenderResult{Valid: true, Problems: []gen.ItemProblem{}}
	for _, p := range pages {
		cfg, err := png.DecodeConfig(bytes.NewReader(p))
		if err != nil {
			return Result(nil)
		}
		out.Pages = append(out.Pages, gen.RenderResultPagesItem{Width: cfg.Width, Height: cfg.Height, PNG: base64.StdEncoding.EncodeToString(p)})
	}
	return out
}
