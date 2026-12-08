package compare

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/printcmd/bench/adapt/gozpl"
	"github.com/ZhijieGears/printcmd/bench/adapt/labelizewasm"
	"github.com/ZhijieGears/printcmd/bench/adapt/zebrash"
	"github.com/ZhijieGears/printcmd/bench/cases"
	"github.com/ZhijieGears/printcmd/gen"
	"github.com/ZhijieGears/printcmd/internal/casejson"
)

const Own = "自己写"

type Candidate struct {
	Name      string
	Footprint string
	Prepare   func(c map[string]any) any
	Run       func(in any) any
}

func (c Candidate) Input(k map[string]any) any {
	if c.Prepare == nil {
		return k
	}
	return c.Prepare(k)
}

type Part struct {
	Name       string
	Input      []string
	Candidates []Candidate
	Check      func(got any, k map[string]any) bool
}

// Parts: only render-zpl has two or more candidates passing fit (launchpad docs/platform/gears.md section 2.3); the
// generation parts and the other render parts are not timed (candidates.yaml says why).
var Parts = []Part{
	{
		Name:  "render-zpl",
		Input: []string{"value"},
		Check: labelaryCheck,
		Candidates: []Candidate{
			{Name: "labelize@wasm", Footprint: "labelizewasm-render-zpl", Prepare: labelizewasm.Prepare, Run: labelizewasm.Run},
			{Name: "zebrash", Footprint: "zebrash-render-zpl", Prepare: zebrash.Prepare, Run: zebrash.Run},
			{Name: "go-zpl", Prepare: gozpl.Prepare, Run: gozpl.Run},
		},
	},
}

func Find(names []string) ([]Part, error) {
	if len(names) == 0 {
		return Parts, nil
	}
	var out []Part
	for _, n := range names {
		i := slices.IndexFunc(Parts, func(p Part) bool { return p.Name == n })
		if i < 0 {
			return nil, fmt.Errorf("no part named %q", n)
		}
		out = append(out, Parts[i])
	}
	return out, nil
}

func (p Part) Cases(root string) ([]map[string]any, []string, error) {
	src, err := cases.Of(p.Name)
	if err != nil {
		return nil, nil, err
	}
	return src.Read(p.Name, root)
}

func (p Part) BenchCandidates(cs []map[string]any) []bench.Candidate {
	var out []bench.Candidate
	for i, c := range p.Candidates {
		if c.Footprint == "" {
			continue
		}
		b := bench.Candidate{Index: i, Calls: make([]func(), len(cs))}
		for j, k := range cs {
			in := c.Input(k)
			b.Calls[j] = func() { c.Run(in) }
		}
		out = append(out, b)
	}
	return out
}

func (p Part) Passes(c Candidate, in any, k map[string]any, echo []string) (pass bool) {
	defer func() {
		if recover() != nil {
			pass = false
		}
	}()
	if p.Check != nil {
		return p.Check(c.Run(in), k)
	}
	return casejson.Matches(c.Run(in), k, p.Input, echo)
}

// labelaryCheck passes a render-zpl result whose pages have the case's sizes and, where tests/sources holds Labelary's
// page of the case, differ from it in at most 3% of their pixels (the Gear's TestRenderMatchesLabelary).
func labelaryCheck(got any, k map[string]any) bool {
	res, ok := got.(gen.RenderResult)
	if !ok || !casejson.Matches(res, k, []string{"value"}, []string{"pages.png"}) {
		return false
	}
	ref, err := labelary()
	if err != nil {
		panic(err)
	}
	want, ok := ref[k["note"].(string)]
	if !ok {
		return true
	}
	share, err := Differ(res.Pages[0].PNG, want)
	return err == nil && share <= 0.03
}

var labelary = sync.OnceValues(func() (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(gearDir(), "tests", "sources", "labelary-render-zpl.json"))
	if err != nil {
		return nil, err
	}
	var ref struct{ Entries []struct{ Note, PNG string } }
	if err := json.Unmarshal(b, &ref); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range ref.Entries {
		out[e.Note] = e.PNG
	}
	return out, nil
})

func gearDir() string {
	for _, dir := range []string{"..", filepath.Join("..", "..")} {
		if _, err := os.Stat(filepath.Join(dir, "gear.yaml")); err == nil {
			return dir
		}
	}
	return ".."
}

func Differ(a, b string) (float64, error) {
	ia, err := decodePNG(a)
	if err != nil {
		return 0, err
	}
	ib, err := decodePNG(b)
	if err != nil {
		return 0, err
	}
	sa, sb := ia.Bounds().Size(), ib.Bounds().Size()
	if sa.X-sb.X > 1 || sb.X-sa.X > 1 || sa.Y-sb.Y > 1 || sb.Y-sa.Y > 1 {
		return 1, nil
	}
	n, d := 0, 0
	for y := 0; y < min(sa.Y, sb.Y); y++ {
		for x := 0; x < min(sa.X, sb.X); x++ {
			n++
			if ink(ia, ia.Bounds().Min.X+x, ia.Bounds().Min.Y+y) != ink(ib, ib.Bounds().Min.X+x, ib.Bounds().Min.Y+y) {
				d++
			}
		}
	}
	return float64(d) / float64(n), nil
}

func decodePNG(b64 string) (image.Image, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(raw))
}

func ink(img image.Image, x, y int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	return (r+g+b)/3 < 0x8000
}
