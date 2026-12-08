package printcmd

import (
	"encoding/base64"
	"encoding/json"
	"image"
	"testing"

	gearkit "github.com/ZhijieGears/gearkit/go"
)

// labelize.wasm is built without labelize's ZPL GS font (data/labelize/no-gs-font.patch): ^GS draws A, B and C as
// ®, © and ™ from DejaVu Sans Mono, and D (UL) and E (CSA) not at all (《ZPL II Programming Guide》, ^GS). Each label
// also has a filled 10 by 10 box, so that it is not empty when the symbol draws nothing.
func TestGraphicSymbols(t *testing.T) {
	s := serverWith(t, dataDir(t), gearkit.Config{})
	for letter, inked := range map[string]bool{"A": true, "B": true, "C": true, "D": false, "E": false} {
		zpl := "^XA^PW200^LL100^FO190,90^GB10,10,10^FS^FO20,20^GSN,60,60^FD" + letter + "^FS^XZ"
		_, _, body, err := post(s.URL+"/render", map[string]any{"language": "zpl", "values": []any{base64.StdEncoding.EncodeToString([]byte(zpl))}})
		var res struct {
			Results []struct{ Pages []struct{ PNG string } }
		}
		if err != nil || json.Unmarshal(body, &res) != nil || len(res.Results) != 1 || len(res.Results[0].Pages) != 1 {
			t.Fatalf("%s: %s %v", letter, body, err)
		}
		img, err := decodePNG(res.Results[0].Pages[0].PNG)
		if err != nil {
			t.Fatal(err)
		}
		if got := inkCount(img) - 100; (got > 0) != inked {
			t.Errorf("^GS %s: %d dots of ink besides the box, want ink %v", letter, got, inked)
		}
	}
}

func inkCount(img image.Image) int {
	n := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if ink(img, x, y) {
				n++
			}
		}
	}
	return n
}
