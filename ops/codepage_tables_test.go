package ops

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ZhijieGears/printcmd/gen"
)

func TestCodePageTablesMatchTheUnicodeFiles(t *testing.T) {
	for name, table := range map[string]*[256]rune{"CP737": &cp737, "CP775": &cp775, "CP857": &cp857, "CP861": &cp861, "CP864": &cp864, "CP869": &cp869} {
		f, err := os.Open(filepath.Join("testdata", "unicode", name+".TXT"))
		if err != nil {
			t.Fatal(err)
		}
		want := [256]rune{}
		for i := range want {
			want[i] = 0xFFFD
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(strings.SplitN(sc.Text(), "#", 2)[0])
			if len(fields) < 2 {
				continue
			}
			b, err1 := strconv.ParseUint(strings.TrimPrefix(fields[0], "0x"), 16, 8)
			r, err2 := strconv.ParseUint(strings.TrimPrefix(fields[1], "0x"), 16, 32)
			if err1 != nil || err2 != nil {
				t.Fatalf("%s: %q", name, sc.Text())
			}
			want[b] = rune(r)
		}
		_ = f.Close()
		if *table != want {
			t.Errorf("%s differs from its Unicode mapping file", name)
		}
	}
}

func TestEveryEncodingRoundTrips(t *testing.T) {
	samples := map[gen.Encoding]string{
		gen.EncodingUtf8: "aé中😀", gen.EncodingShiftJis: "aｱ日本", gen.EncodingGbk: "a中文", gen.EncodingGb18030: "a中😀",
		gen.EncodingEucKr: "a한글", gen.EncodingBig5: "a發票",
	}
	for _, e := range gen.Encoding("").AllValues() {
		c := CharsetOf(e)
		if sample, ok := samples[e]; ok {
			var b []byte
			for _, r := range sample {
				var has bool
				if b, has = c.Rune(b, r); !has {
					t.Errorf("%s does not hold %q", e, r)
				}
			}
			var got []rune
			for len(b) > 0 {
				r, n := c.Decode(b)
				got, b = append(got, r), b[n:]
			}
			if string(got) != sample {
				t.Errorf("%s reads back %q for %q", e, string(got), sample)
			}
			continue
		}
		if c.Multibyte() {
			t.Errorf("%s has no sample", e)
			continue
		}
		for i := 0x20; i < 0x100; i++ {
			r, _ := c.Decode([]byte{byte(i)})
			if r == 0xFFFD {
				continue
			}
			b, ok := c.rune(nil, r)
			if !ok || len(b) != 1 {
				t.Errorf("%s: byte %#x reads as %q, which does not write back", e, i, r)
				continue
			}
			if back, _ := c.Decode(b); back != r {
				t.Errorf("%s: %q writes as %#x, which reads as %q", e, r, b[0], back)
			}
		}
	}
}

func TestDecomposedCharacters(t *testing.T) {
	c := CharsetOf(gen.EncodingWindows1258)
	for r, want := range map[rune]string{'ệ': "\xea\xf2", 'ừ': "\xfd\xcc", 'é': "\xe9"} {
		if b, ok := c.Rune(nil, r); !ok || string(b) != want {
			t.Errorf("windows-1258 %q: % x %v, want % x", r, b, ok, want)
		}
	}
	if _, ok := CharsetOf(gen.EncodingCp437).Rune(nil, 'ệ'); ok {
		t.Error("cp437 writes ệ")
	}
}
