package ops

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The problem kinds the code defines are the x-extensible-enum of ProblemKind in contract/openapi.yaml.
func TestProblemKindsMatchTheContract(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)ProblemKind:.*?x-extensible-enum: \[([^\]]*)\]`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no ProblemKind x-extensible-enum in the contract")
	}
	var want []string
	for _, k := range strings.Split(string(m[1]), ",") {
		want = append(want, strings.TrimSpace(k))
	}
	got := []string{
		string(ProblemMissing), string(ProblemUnsupported), string(ProblemFontRequired), string(ProblemUnencodable),
		string(ProblemScript), string(ProblemData), string(ProblemImage), string(ProblemPixels), string(ProblemUnreadable),
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("code %v, contract %v", got, want)
	}
}
