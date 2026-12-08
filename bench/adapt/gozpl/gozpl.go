package gozpl

import (
	"bytes"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
	"github.com/StirlingMarketingGroup/go-zpl/render"

	"github.com/ZhijieGears/printcmd/bench/adapt/zplcase"
)

func Prepare(c map[string]any) any { return zplcase.Prepare(c) }

func Run(in any) any {
	x, _ := in.(zplcase.Input)
	labels, err := zpl.ParseAll(string(x.Data))
	if err != nil || len(labels) == 0 {
		return zplcase.Result(nil)
	}
	w, h := x.Declared()
	dpi := map[int]zpl.DPI{8: zpl.DPI203, 12: zpl.DPI300, 24: zpl.DPI600}[x.Dpmm]
	r := render.New(dpi).WithSize(w, h)
	var pages [][]byte
	for _, l := range labels {
		var b bytes.Buffer
		if err := r.RenderPNG(l, &b); err != nil {
			return zplcase.Result(nil)
		}
		pages = append(pages, b.Bytes())
	}
	return zplcase.Result(pages)
}
