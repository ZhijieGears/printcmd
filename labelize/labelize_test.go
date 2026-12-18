package labelize_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/printcmd"
	"github.com/ZhijieGears/printcmd/labelize"
)

func renderer(t *testing.T) *labelize.Renderer {
	t.Helper()
	dir := t.TempDir()
	if err := datapack.Install(dir, printcmd.Manifest); err != nil {
		t.Fatal(err)
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "labelize.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := labelize.New(wasm, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	return r
}

// longZPL is n labels of 4 by 6 inches at 8 dots per mm, each with twenty lines of scalable text over a thick box;
// labelize.wasm draws 40 of them in about 0.7 s (measured on the development machine, wazero v1.12.0).
func longZPL(n int) []byte {
	var b strings.Builder
	for range n {
		b.WriteString("^XA^PW812^LL1218")
		for y := 0; y < 1200; y += 60 {
			b.WriteString("^FO10," + strconv.Itoa(y) + "^A0N,50,50^FDThe quick brown fox jumps over^FS")
		}
		b.WriteString("^FO0,0^GB812,1218,400^FS^XZ")
	}
	return []byte(b.String())
}

func TestRenderReturnsAtItsDeadline(t *testing.T) {
	r := renderer(t)
	render := func(ctx context.Context, data []byte) ([][]byte, error) {
		return r.Render(ctx, labelize.ZPL, data, 8, 812, 1218)
	}
	small := []byte("^XA^FO50,50^A0N,30,30^FDdeadline^FS^XZ")
	want, err := render(context.Background(), small)
	if err != nil || len(want) != 1 {
		t.Fatalf("small label: %d pages, %v", len(want), err)
	}
	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if pages, err := render(expired, small); !errors.Is(err, context.DeadlineExceeded) || pages != nil {
		t.Errorf("render past the deadline: %d pages, %v; want none and context.DeadlineExceeded", len(pages), err)
	}
	if got, err := render(context.Background(), small); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("render after an expired deadline: %d pages, %v; want the same pages as before", len(got), err)
	}
	long := longZPL(40)
	start := time.Now()
	if _, err := render(context.Background(), long); err != nil {
		t.Fatal(err)
	}
	whole := time.Since(start)
	t.Logf("a whole render of 40 labels took %v", whole)
	ctx, cancel := context.WithTimeout(context.Background(), whole/20)
	defer cancel()
	start = time.Now()
	if pages, err := render(ctx, long); !errors.Is(err, context.DeadlineExceeded) || pages != nil {
		t.Fatalf("render of %v under a deadline of %v: %d pages, %v; want none and context.DeadlineExceeded", whole, whole/20, len(pages), err)
	}
	if took := time.Since(start); took > whole/2 {
		t.Errorf("the render returned after %v under a deadline of %v; a whole render takes %v", took, whole/20, whole)
	}
	if got, err := render(context.Background(), small); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("render after one past its deadline: %d pages, %v; want the same pages as before", len(got), err)
	}
}
