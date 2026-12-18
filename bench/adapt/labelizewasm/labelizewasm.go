// Package labelizewasm renders with the Gear: labelize 1.13.0 built for WebAssembly (labelize.wasm, the file gear.yaml lists),
// run by gearkit's wasmpool through ops.Render.
package labelizewasm

import (
	"context"
	"errors"
	"os"
	"sync"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/printcmd"
	"github.com/ZhijieGears/printcmd/labelize"
	"github.com/ZhijieGears/printcmd/ops"

	"github.com/ZhijieGears/printcmd/bench/adapt/zplcase"
)

var renderer = sync.OnceValues(func() (*labelize.Renderer, error) {
	m, err := datapack.ParseManifest(printcmd.Manifest)
	if err != nil {
		return nil, err
	}
	for _, d := range m.Data {
		if d.Name == "labelize" {
			path, err := datapack.Fetch(d.Release, d.SHA256)
			if err != nil {
				return nil, err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			return labelize.New(b, 1)
		}
	}
	return nil, errors.New("gear.yaml lists no labelize")
})

type input struct {
	r     *labelize.Renderer
	o     ops.RenderOptions
	value string
}

func Prepare(c map[string]any) any {
	r, err := renderer()
	if err != nil {
		panic(err)
	}
	in := zplcase.Prepare(c)
	o, err := ops.RenderOptionsOf(&in.Request)
	if err != nil {
		panic(err)
	}
	return input{r: r, o: o, value: in.Value}
}

func Run(in any) any {
	x, _ := in.(input)
	res, err := ops.Render(context.Background(), x.r, x.o, x.value)
	if err != nil {
		panic(err)
	}
	return res
}
