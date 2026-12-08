package data

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ZhijieGears/gearkit/go/datapack/build"
)

const rustDist = "https://static.rust-lang.org/dist/"

func Recipes() map[string]build.Recipe {
	return map[string]build.Recipe{
		"labelize": {File: &build.File{
			Name: "labelize.wasm", Version: "1.13.0", License: "MIT AND BSD-3-Clause AND Apache-2.0 AND OFL-1.1 AND Bitstream-Vera AND Zlib AND Unicode-3.0 AND BSD-2-Clause",
			Attribution: "labelize 1.13.0 (https://github.com/GOODBOY008/labelize, MIT AND BSD-3-Clause) without its ZPL GS font (data/labelize/no-gs-font.patch), with its embedded fonts Roboto Condensed (Apache-2.0), DejaVu Sans Mono (Bitstream Vera) and an East Asian bitmap font from GNU Unifont (OFL-1.1), and the crates of data/labelize/Cargo.lock, built for WebAssembly with Rust 1.99.1 by data/labelize/build.sh",
			Inputs:      append(rustToolchain(), crates()...),
			Build: func(inputs map[string]string, out string) error {
				args := []string{"data/labelize/build.sh", out, inputs["rustc"], inputs["cargo"], inputs["rust-std"], inputs["rust-std-wasm32-wasip1"]}
				for _, c := range crates() {
					args = append(args, inputs[c.Name])
				}
				cmd := exec.Command("bash", args...) //nolint:gosec // the recipe's script and the inputs gearkit fetched by sha256
				cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
				return cmd.Run()
			},
			SHA256: "3bce5978dad50e63e6c07106505108457227939ca4f8ec8eadc02e34d3f5159b",
		}},
	}
}

// rustToolchain is Rust 1.99.1 for each host and the standard library for wasm32-wasip1; sha256 as
// https://static.rust-lang.org/dist/ publishes them beside each archive (2026-12-05).
func rustToolchain() []build.Input {
	hosts := []struct{ platform, triple, rustc, cargo, std string }{
		{"linux/amd64", "x86_64-unknown-linux-gnu", "2ff05ff9c08a90861e7f6e4065b40a8b87463b4576186fd613871c3e37f2091f", "53f3521949404d595efb06a55c12c5658d4ed1c75566f33d3d514eaebe70bd8a", "109b074225bf5b9ea3820890876bfdf4ed161adbfaf94b2b4b5984c85ee5d958"},
		{"linux/arm64", "aarch64-unknown-linux-gnu", "acdcdfe09ae1f103aa9a2b7f88903a9588bc2e99288af10e6fbf5514e2e49f25", "5156832e0c1254e9b49a79edabdc6d4c35f32f8fc1cf3ca700f268ff96087ab0", "e25668477083d6a9ddb87b9beb9c00742225f38233ccb4bfba3afa7a07427f52"},
		{"darwin/amd64", "x86_64-apple-darwin", "203feef2c2165d7dda1f30ccf75590f72a6abc52ce259ed1c418de84a6887698", "6636dabcec164909d1c6eb9e2c596148787c84f7d3a02ff68a141569077f80b5", "484d5b88b424ddd29df196e1eb9420c8335bb5fac90a3c37140253345a8c65c4"},
		{"darwin/arm64", "aarch64-apple-darwin", "23948a0a9c162fd2952defb3fb0462c44e8fcfd1a4ab8a274a1e1bdb2cf810a3", "685e563d94db1f003ffa5f5831439eec02569b9950b69867953c8213269c1eaf", "fe79d6ab5a0321de26463999d8c112b8ad3eafbcbcf822d66a2300b45dde1031"},
	}
	in := []build.Input{{
		Name: "rust-std-wasm32-wasip1", URL: rustDist + "rust-std-1.99.1-wasm32-wasip1.tar.xz",
		SHA256: "d498fbff3fd032f2f5fabc299e5cbf7bc9d64abac6e389fc1a315b69821b48c4",
	}}
	for _, h := range hosts {
		in = append(in,
			build.Input{Name: "rustc", Platform: h.platform, URL: rustDist + "rustc-1.99.1-" + h.triple + ".tar.xz", SHA256: h.rustc},
			build.Input{Name: "cargo", Platform: h.platform, URL: rustDist + "cargo-1.99.1-" + h.triple + ".tar.xz", SHA256: h.cargo},
			build.Input{Name: "rust-std", Platform: h.platform, URL: rustDist + "rust-std-1.99.1-" + h.triple + ".tar.xz", SHA256: h.std},
		)
	}
	return in
}

// crates gives every crate data/labelize/Cargo.lock pins from crates.io, with the checksum Cargo records: the sha256 of
// the .crate file (https://doc.rust-lang.org/cargo/reference/registry-index.html).
func crates() []build.Input {
	b, err := os.ReadFile(filepath.Join("data", "labelize", "Cargo.lock"))
	if err != nil {
		return nil
	}
	var out []build.Input
	var name, version string
	for line := range strings.Lines(string(b)) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		switch k {
		case "name":
			name = v
		case "version":
			version = v
		case "checksum":
			out = append(out, build.Input{
				Name:   "crate-" + name + "-" + version,
				URL:    "https://static.crates.io/crates/" + name + "/" + name + "-" + version + ".crate",
				SHA256: v,
			})
		}
	}
	return out
}
