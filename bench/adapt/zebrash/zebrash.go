package zebrash

import (
	"bytes"

	"github.com/ingridhq/zebrash"
	"github.com/ingridhq/zebrash/drawers"

	"github.com/ZhijieGears/printcmd/bench/adapt/zplcase"
)

func Prepare(c map[string]any) any { return zplcase.Prepare(c) }

func Run(in any) any {
	x, _ := in.(zplcase.Input)
	labels, err := zebrash.NewParser().Parse(x.Data)
	if err != nil {
		return zplcase.Result(nil)
	}
	w, h := x.Declared()
	var pages [][]byte
	for _, l := range labels {
		var b bytes.Buffer
		opts := drawers.DrawerOptions{LabelWidthMm: float64(w) / float64(x.Dpmm), LabelHeightMm: float64(h) / float64(x.Dpmm), Dpmm: x.Dpmm}
		if err := zebrash.NewDrawer().DrawLabelAsPng(l, &b, opts); err != nil {
			return zplcase.Result(nil)
		}
		pages = append(pages, b.Bytes())
	}
	return zplcase.Result(pages)
}
