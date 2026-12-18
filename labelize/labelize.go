// Package labelize runs labelize.wasm, labelize 1.13.0 built for WebAssembly by data/labelize/build.sh with the glue
// of data/labelize/src/lib.rs, through gearkit's wasmpool.
package labelize

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"

	"github.com/ZhijieGears/gearkit/go/wasmpool"
)

type Language int

const (
	ZPL  Language = 0
	EPL  Language = 1
	TSPL Language = 2
)

var ErrData = errors.New("the command data cannot be parsed or drawn")

type Renderer struct{ pool *wasmpool.Pool }

func New(wasm []byte, instances int) (*Renderer, error) {
	p, err := wasmpool.New(wasm, wasmpool.Config{
		Name: "labelize.wasm", Alloc: "lz_alloc", Free: "lz_free", FreeSized: true,
		Exports: []string{"lz_render", "lz_result", "lz_result_len"}, Instances: instances,
	})
	if err != nil {
		return nil, err
	}
	return &Renderer{pool: p}, nil
}

func (r *Renderer) Close(ctx context.Context) error { return r.pool.Close(ctx) }

func (r *Renderer) Render(ctx context.Context, lang Language, data []byte, dpmm, width, height int) ([][]byte, error) {
	if lang == ZPL {
		data = bytes.ReplaceAll(data, []byte("^PQ"), []byte("^FX"))
	}
	var pages [][]byte
	err := r.pool.With(ctx, func(err error) bool { return errors.Is(err, ErrData) }, func(in *wasmpool.Instance) error {
		d, err := in.Put(ctx, data, 0)
		if err != nil {
			return err
		}
		defer in.Release(ctx, d)
		res, err := in.Func("lz_render").Call(ctx, uint64(lang), uint64(d.P), uint64(len(data)), uint64(dpmm), uint64(width), uint64(height)) //nolint:gosec // sizes within the contract's limits
		if err != nil {
			return err
		}
		if int32(res[0]) <= 0 { //nolint:gosec // lz_render returns an i32
			return ErrData
		}
		p, err := in.Func("lz_result").Call(ctx)
		if err != nil {
			return err
		}
		n, err := in.Func("lz_result_len").Call(ctx)
		if err != nil {
			return err
		}
		out, err := in.Read(wasmpool.Buf{P: uint32(p[0]), N: uint32(n[0])}, uint32(n[0])) //nolint:gosec // a wasm32 pointer and length
		if err != nil {
			return err
		}
		for len(out) >= 4 {
			k := binary.LittleEndian.Uint32(out)
			if uint64(k)+4 > uint64(len(out)) {
				return errors.New("labelize.wasm returned a truncated page")
			}
			pages = append(pages, out[4:4+k])
			out = out[4+k:]
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pages, nil
}
