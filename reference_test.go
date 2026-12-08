package printcmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"
)

// maxDiffer is the share of pixels a ZPL page may differ from Labelary's page of the same data: the fonts are open
// substitutes of the printer's, so text edges differ; bars, modules and boxes match (render cases at 0.03% to 1.07%,
// labelize 1.13.0 against Labelary on 2026-12-08).
const maxDiffer = 0.03

// Pages of ZPL render cases match the Labelary emulator's (tests/sources/labelary-render-zpl.json, launchpad
// docs/platform/gears.md section 2.4).
func TestRenderMatchesLabelary(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("tests", "sources", "labelary-render-zpl.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ref struct {
		Entries []struct{ Note, PNG string }
	}
	if err := json.Unmarshal(b, &ref); err != nil {
		t.Fatal(err)
	}
	cases := map[string]map[string]any{}
	for _, c := range readCases(t, filepath.Join("tests", "cases", "render.json")).Cases {
		note, _ := c["note"].(string)
		cases[note] = c
	}
	s := serverWith(t, dataDir(t), gearkit.Config{})
	for _, e := range ref.Entries {
		c, ok := cases[e.Note]
		if !ok {
			t.Errorf("no render case %q", e.Note)
			continue
		}
		req := map[string]any{"values": []any{c["value"]}}
		params, _ := c["params"].(map[string]any)
		for k, v := range params {
			req[k] = v
		}
		_, _, body, err := post(s.URL+"/render", req)
		var res struct {
			Results []struct{ Pages []struct{ PNG string } }
		}
		if err != nil || json.Unmarshal(body, &res) != nil || len(res.Results) != 1 || len(res.Results[0].Pages) != 1 {
			t.Errorf("%s: %s %v", e.Note, body, err)
			continue
		}
		share, err := differ(res.Results[0].Pages[0].PNG, e.PNG)
		if err != nil {
			t.Errorf("%s: %v", e.Note, err)
			continue
		}
		t.Logf("%s: %.2f%% of pixels differ from Labelary", e.Note, share*100)
		if share > maxDiffer {
			t.Errorf("%s: %.2f%% of pixels differ from Labelary, more than %.0f%%", e.Note, share*100, maxDiffer*100)
		}
	}
}

func differ(a, b string) (float64, error) {
	ia, err := decodePNG(a)
	if err != nil {
		return 0, err
	}
	ib, err := decodePNG(b)
	if err != nil {
		return 0, err
	}
	sa, sb := ia.Bounds().Size(), ib.Bounds().Size()
	if abs(sa.X-sb.X) > 1 || abs(sa.Y-sb.Y) > 1 {
		return 1, nil
	}
	n, d := 0, 0
	for y := ia.Bounds().Min.Y; y < ia.Bounds().Min.Y+min(sa.Y, sb.Y); y++ {
		for x := ia.Bounds().Min.X; x < ia.Bounds().Min.X+min(sa.X, sb.X); x++ {
			n++
			if ink(ia, x, y) != ink(ib, x-ia.Bounds().Min.X+ib.Bounds().Min.X, y-ia.Bounds().Min.Y+ib.Bounds().Min.Y) {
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

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
