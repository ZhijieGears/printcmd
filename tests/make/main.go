// Command make writes the cases of tests/cases: each expected command stream is written here by hand from the
// language's manual (the page each case cites in source), and encoded the way the contract returns it (base64). It
// never calls the Gear's code (launchpad docs/platform/gears.md section 2.4).
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

const (
	zplGuide  = "https://www.zebra.com/content/dam/zebra/manuals/printers/common/programming/zpl-zbi2-pm-en.pdf#page="
	tsplGuide = "https://fs.tscprinters.com/system/files/31-0000001-00_tspl_tspl2_programming_3_0.pdf#page="
	eplGuide  = "https://www.zebra.com/content/dam/support-dam/en/documentation/unrestricted/guide/software/epl2-pm-en.pdf#page="
	epson     = "https://download4.epson.biz/sec_pubs/pos/reference_en/escpos/"
)

type obj = map[string]any

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tests/make <directory>")
		os.Exit(2)
	}
	files := map[string]any{
		"cases/generateLabel.json":   obj{"operation": "generateLabel", "cases": labelCases()},
		"cases/generateReceipt.json": obj{"operation": "generateReceipt", "cases": receiptCases()},
		"cases/render.json":          obj{"operation": "render", "echo": []string{"pages.png"}, "cases": renderCases()},
	}
	for name, v := range files {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(v); err != nil {
			panic(err)
		}
		path := filepath.Join(os.Args[1], name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			panic(err)
		}
		if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
			panic(err)
		}
	}
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func ok(note, source string, params obj, item string, value any, commands string) obj {
	return obj{"note": note, "source": source, "params": params, item: value, "valid": true, "problems": []any{}, "data": b64(commands)}
}

func bad(note, source string, params obj, item string, value any, problems ...obj) obj {
	return obj{"note": note, "source": source, "params": params, item: value, "valid": false, "problems": problems}
}

func problem(kind string, element int, detail string) obj {
	p := obj{"problem": kind, "element": element}
	if detail != "" {
		p["detail"] = detail
	}
	return p
}

func label(w, h int, elements ...obj) obj {
	if elements == nil {
		elements = []obj{}
	}
	return obj{"width": w, "height": h, "elements": elements}
}

func zpl(w, h int, mn string, fields string, copies int) string {
	return fmt.Sprintf("^XA\n^CI28\n^PW%d\n^LL%d\n^MN%s\n%s^PQ%d\n^XZ\n", w, h, mn, fields, copies)
}

func tspl(w, h int, media, codepage string, commands []string, copies int) string {
	lines := append([]string{fmt.Sprintf("SIZE %d dot,%d dot", w, h), media, "CODEPAGE " + codepage, "CLS"}, commands...)
	lines = append(lines, fmt.Sprintf("PRINT %d", copies))
	return strings.Join(lines, "\r\n") + "\r\n"
}

func epl(w int, q, i string, commands []string, copies int) string {
	lines := []string{"", "N", fmt.Sprintf("q%d", w), q}
	if i != "" {
		lines = append(lines, i)
	}
	lines = append(lines, commands...)
	lines = append(lines, fmt.Sprintf("P%d", copies))
	return strings.Join(lines, "\n") + "\n"
}

func labelCases() []obj {
	z := obj{"language": "zpl"}
	t := obj{"language": "tspl"}
	e := obj{"language": "epl"}
	text := func(x, y int, s string, h int, more ...any) obj {
		o := obj{"type": "text", "x": x, "y": y, "text": s, "height": h}
		for k := 0; k+1 < len(more); k += 2 {
			o[fmt.Sprint(more[k])] = more[k+1]
		}
		return o
	}
	el := func(kind string, x, y int, more ...any) obj {
		o := obj{"type": kind, "x": x, "y": y}
		for k := 0; k+1 < len(more); k += 2 {
			o[fmt.Sprint(more[k])] = more[k+1]
		}
		return o
	}
	var out []obj

	out = append(out,
		ok("zpl: Spanish text in font 0 under ^CI28", zplGuide+"60", z, "label",
			label(400, 200, text(10, 20, "Señor Muñoz, 12,50 €", 30)),
			zpl(400, 200, "Y", "^FO10,20^A0N,30,30^FDSeñor Muñoz, 12,50 €^FS\n", 1)),
		ok("zpl: ^ ~ and _ in field data are written as hex escapes under ^FH", zplGuide+"193", z, "label",
			label(400, 200, text(0, 0, "a^b~c_d", 20, "width", 15)),
			zpl(400, 200, "Y", "^FO0,0^A0N,20,15^FH^FDa_5Eb_7Ec_5Fd^FS\n", 1)),
		ok("zpl: Chinese text in a stored font by name with ^A@, rotated 90 degrees", zplGuide+"62", z, "label",
			label(400, 300, text(50, 10, "中文标签", 40, "font", "E:SIMSUN.TTF", "rotation", 90)),
			zpl(400, 300, "Y", "^FO50,10^A@R,40,40,E:SIMSUN.TTF^FD中文标签^FS\n", 1)),
		bad("zpl: Chinese text without a font", zplGuide+"60", z, "label",
			label(400, 300, text(0, 0, "价格 Precio", 30)), problem("font_required", 0, "价")),
		bad("zpl: Hebrew is not written yet", zplGuide+"155", z, "label",
			label(400, 300, text(0, 0, "שלום", 30, "font", "E:ARIAL.TTF")), problem("script", 0, "ש")),
		ok("zpl: a text block of two centred lines with ^FB", zplGuide+"186", z, "label",
			label(400, 300, text(0, 0, "Envío urgente a Madrid", 30, "block_width", 300, "max_lines", 2, "line_spacing", 4, "align", "center")),
			zpl(400, 300, "Y", "^FO0,0^A0N,30,30^FB300,2,4,C,0^FDEnvío urgente a Madrid^FS\n", 1)),
		ok("zpl: Code 128 in automatic mode, a > written >0", zplGuide+"94", z, "label",
			label(600, 300, el("barcode", 20, 30, "symbology", "code128", "data", "A>B-123", "height", 80)),
			zpl(600, 300, "Y", "^BY2,3.0,80\n^FO20,30^BCN,80,Y,N,N,A^FDA>0B-123^FS\n", 1)),
		ok("zpl: GS1-128 in UCC/EAN mode D with the AIs in brackets", zplGuide+"94", z, "label",
			label(600, 300, el("barcode", 20, 30, "symbology", "gs1-128", "data", "(00)084123456789012345(10)LOT7", "height", 100, "module", 3)),
			zpl(600, 300, "Y", "^BY3,3.0,100\n^FO20,30^BCN,100,Y,N,N,D^FD(00)084123456789012345(10)LOT7^FS\n", 1)),
		ok("zpl: EAN-13 given with its check digit, written without it (^BE adds it)", zplGuide+"109", z, "label",
			label(400, 200, el("barcode", 10, 10, "symbology", "ean-13", "data", "8412345678905", "height", 60, "human_readable", false)),
			zpl(400, 200, "Y", "^BY2,3.0,60\n^FO10,10^BEN,60,N,N^FD841234567890^FS\n", 1)),
		bad("zpl: an EAN-13 check digit that does not match", "https://www.gs1.org/services/how-calculate-check-digit-manually", z, "label",
			label(400, 200, el("barcode", 10, 10, "symbology", "ean-13", "data", "8412345678901", "height", 60)), problem("data", 0, "8412345678901")),
		ok("zpl: Code 39 with a 2.5 ratio, ITF and Codabar with start and stop as ^BK parameters", zplGuide+"118", z, "label",
			label(800, 600,
				el("barcode", 10, 10, "symbology", "code39", "data", "CODE-39", "height", 50, "ratio", 2.5),
				el("barcode", 10, 100, "symbology", "itf", "data", "12345678", "height", 50),
				el("barcode", 10, 200, "symbology", "codabar", "data", "A40156B", "height", 50, "module", 3),
				el("barcode", 10, 300, "symbology", "code93", "data", "Code-93", "height", 50, "rotation", 180),
				el("barcode", 10, 400, "symbology", "upc-a", "data", "03600029145", "height", 50),
				el("barcode", 300, 400, "symbology", "ean-8", "data", "96385074", "height", 50)),
			zpl(800, 600, "Y", "^BY2,2.5,50\n^FO10,10^B3N,N,50,Y,N^FDCODE-39^FS\n"+
				"^BY2,3.0,50\n^FO10,100^B2N,50,Y,N,N^FD12345678^FS\n"+
				"^BY3,3.0,50\n^FO10,200^BKN,N,50,Y,N,A,B^FD40156^FS\n"+
				"^BY2,3.0,50\n^FO10,300^BAI,50,Y,N,N^FDCode-93^FS\n"+
				"^BY2,3.0,50\n^FO10,400^BUN,50,Y,N,Y^FD03600029145^FS\n"+
				"^BY2,3.0,50\n^FO300,400^B8N,50,Y,N^FD9638507^FS\n", 1)),
		ok("zpl: QR Code of ASCII data in automatic input, Data Matrix and PDF417", zplGuide+"128", z, "label",
			label(800, 600,
				el("qr", 10, 10, "data", "https://example.com/es", "module", 4, "ecc", "Q"),
				el("datamatrix", 300, 10, "data", "PEDIDO-1~2", "module", 5),
				el("pdf417", 10, 300, "data", "PDF417 DATA", "height", 6, "security", 3, "columns", 4)),
			zpl(800, 600, "Y", "^FO10,10^BQN,2,4,Q^FDQA,https://example.com/es^FS\n"+
				"^FO300,10^BXN,5,200,,,,`^FH^FDPEDIDO-1_7E2^FS\n"+
				"^BY2\n^FO10,300^B7N,6,3,4^FDPDF417 DATA^FS\n", 1)),
		ok("zpl: QR Code of UTF-8 data in manual byte mode with the byte count", zplGuide+"128", z, "label",
			label(400, 400, el("qr", 0, 0, "data", "订单 Nº5")),
			zpl(400, 400, "Y", "^FO0,0^BQN,2,4,M^FDMM,B0011订单 Nº5^FS\n", 1)),
		bad("zpl: a rotated QR Code (^BQ is always normal)", zplGuide+"128", z, "label",
			label(400, 400, el("qr", 0, 0, "data", "x", "rotation", 90)), problem("unsupported", 0, "rotation")),
		ok("zpl: box, filled box, horizontal and diagonal lines, ellipse on black mark media, 3 copies", zplGuide+"210",
			obj{"language": "zpl", "media": "mark"}, "label",
			obj{"width": 400, "height": 300, "copies": 3, "elements": []obj{
				el("box", 5, 5, "width", 390, "height", 290, "thickness", 4),
				el("box", 10, 10, "width", 50, "height", 20, "thickness", 30),
				el("line", 300, 100, "x2", 20, "y2", 100, "thickness", 3),
				el("line", 20, 150, "x2", 120, "y2", 250, "thickness", 2),
				el("line", 20, 250, "x2", 120, "y2", 150),
				el("ellipse", 200, 150, "width", 120, "height", 80, "thickness", 2),
			}},
			zpl(400, 300, "M", "^FO5,5^GB390,290,4,B,0^FS\n^FO10,10^GB50,20,20,B,0^FS\n^FO20,100^GB280,3,3,B,0^FS\n"+
				"^FO20,150^GD100,100,2,B,L^FS\n^FO20,150^GD100,100,1,B,R^FS\n^FO200,150^GE120,80,2,B^FS\n", 3)),
		ok("zpl: a 9 by 2 image as ^GF hexadecimal rows, dark pixels set", zplGuide+"215", obj{"language": "zpl", "media": "continuous"}, "label",
			label(100, 100, el("image", 4, 6, "image", checkerPNG)),
			zpl(100, 100, "N", "^FO4,6^GFA,4,4,2,AA80D500^FS\n", 1)),
		bad("zpl: a text without height and a bar code without symbology", zplGuide+"60", z, "label",
			label(400, 200, obj{"type": "text", "x": 0, "y": 0, "text": "x"}, obj{"type": "barcode", "x": 0, "y": 0, "data": "1", "height": 10}),
			problem("missing", 0, "height"), problem("missing", 1, "symbology")),
	)

	out = append(out,
		ok("tspl: Spanish text in font 0 sized in points, UTF-8 code page, 3 mm gap", tsplGuide+"132", t, "label",
			label(400, 240, text(10, 20, `Pedro "Pepe" Núñez`, 30)),
			tspl(400, 240, "GAP 24 dot,0 dot", "UTF-8", []string{`TEXT 10,20,"0",0,11,11,"Pedro \["]Pepe\["] Núñez"`}, 1)),
		ok("tspl: fixed pitch font 3 multiplied to 48 dots, rotated 270; ROMAN.TTF at 300 dpi", tsplGuide+"132", obj{"language": "tspl", "dpi": 300}, "label",
			label(600, 400, text(10, 300, "LOTE 42", 48, "font", "3", "rotation", 270), text(100, 20, "Hola", 50, "font", "ROMAN.TTF")),
			tspl(600, 400, "GAP 36 dot,0 dot", "UTF-8", []string{`TEXT 10,300,"3",270,2,2,"LOTE 42"`, `TEXT 100,20,"ROMAN.TTF",0,12,12,"Hola"`}, 1)),
		ok("tspl: Chinese in GBK with the Asian font TSS24.BF2 doubled", tsplGuide+"42", obj{"language": "tspl", "encoding": "gbk"}, "label",
			label(400, 240, text(10, 10, "中文", 48, "font", "TSS24.BF2")),
			tspl(400, 240, "GAP 24 dot,0 dot", "936", []string{"TEXT 10,10,\"TSS24.BF2\",0,2,2,\"\xd6\xd0\xce\xc4\""}, 1)),
		bad("tspl: Chinese without a font", tsplGuide+"132", t, "label",
			label(400, 240, text(0, 0, "中文", 24)), problem("font_required", 0, "中")),
		bad("tspl: a character code page 850 lacks, rejected", tsplGuide+"42", obj{"language": "tspl", "encoding": "cp850"}, "label",
			label(400, 240, text(0, 0, "Precio 5 €", 24)), problem("unencodable", 0, "€")),
		ok("tspl: a character code page 850 lacks, replaced by ?", tsplGuide+"42", obj{"language": "tspl", "encoding": "cp850", "unencodable": "replace"}, "label",
			label(400, 240, text(0, 0, "Año 5 €", 24)),
			tspl(400, 240, "GAP 24 dot,0 dot", "850", []string{"TEXT 0,0,\"0\",0,9,9,\"A\xa4o 5 ?\""}, 1)),
		ok("tspl: a right-aligned BLOCK of two lines", tsplGuide+"136", t, "label",
			label(400, 240, text(0, 0, "Calle Mayor 1, Madrid", 24, "block_width", 200, "max_lines", 2, "line_spacing", 4, "align", "right")),
			tspl(400, 240, "GAP 24 dot,0 dot", "UTF-8", []string{`BLOCK 0,0,200,52,"0",0,9,9,4,3,"Calle Mayor 1, Madrid"`}, 1)),
		ok("tspl: Code 128, Code 39 at ratio 3, EAN-13 and ITF with human readable text centred", tsplGuide+"74", t, "label",
			label(800, 600,
				el("barcode", 10, 10, "symbology", "code128", "data", "ABC-123", "height", 60),
				el("barcode", 10, 100, "symbology", "code39", "data", "CODE39", "height", 60, "module", 3),
				el("barcode", 10, 200, "symbology", "ean-13", "data", "841234567890", "height", 60, "human_readable", false),
				el("barcode", 10, 300, "symbology", "itf", "data", "1234", "height", 60, "ratio", 2.5)),
			tspl(800, 600, "GAP 24 dot,0 dot", "UTF-8", []string{
				`BARCODE 10,10,"128",60,2,0,2,2,"ABC-123"`, `BARCODE 10,100,"39",60,2,0,3,9,"CODE39"`,
				`BARCODE 10,200,"EAN13",60,0,0,2,2,"841234567890"`, `BARCODE 10,300,"25",60,2,0,2,5,"1234"`,
			}, 1)),
		ok("tspl: GS1-128 as 128M with !105 start C and !102 FNC1 after the variable length AI", tsplGuide+"74", t, "label",
			label(800, 300, el("barcode", 10, 10, "symbology", "gs1-128", "data", "(10)AB12(01)08412345678905", "height", 80)),
			tspl(800, 300, "GAP 24 dot,0 dot", "UTF-8", []string{`BARCODE 10,10,"128M",80,2,0,2,2,"!105!10210AB12!1020108412345678905"`}, 1)),
		ok("tspl: QR Code, Data Matrix and PDF417 with their options, on black mark media", tsplGuide+"114", obj{"language": "tspl", "media": "mark", "gap": 16}, "label",
			label(600, 400,
				el("qr", 10, 10, "data", "https://example.com/中文", "module", 5, "ecc", "H", "rotation", 90),
				el("datamatrix", 300, 10, "data", "DM-1"),
				el("pdf417", 10, 250, "data", "PDF", "module", 3, "height", 9, "security", 2)),
			tspl(600, 400, "BLINE 16 dot,0 dot", "UTF-8", []string{
				`QRCODE 10,10,H,5,A,90,"https://example.com/中文"`, `DMATRIX 300,10,300,390,x4,r0,"DM-1"`,
				`PDF417 10,250,590,150,0,W3,H9,E2,"PDF"`,
			}, 1)),
		ok("tspl: box, filled bar, vertical line, diagonal and ellipse on continuous media, 2 copies", tsplGuide+"88", obj{"language": "tspl", "media": "continuous"}, "label",
			obj{"width": 400, "height": 300, "copies": 2, "elements": []obj{
				el("box", 5, 5, "width", 390, "height", 290, "thickness", 3),
				el("box", 20, 20, "width", 40, "height", 10, "thickness", 5),
				el("line", 200, 250, "x2", 200, "y2", 50, "thickness", 2),
				el("line", 20, 50, "x2", 120, "y2", 150, "thickness", 2),
				el("ellipse", 250, 100, "width", 100, "height", 60, "thickness", 2),
			}},
			tspl(400, 300, "GAP 0,0", "UTF-8", []string{
				"BOX 5,5,395,295,3", "BAR 20,20,40,10", "BAR 200,50,2,200",
				"DIAGONAL 20,50,120,150,2", "ELLIPSE 250,100,100,60,2",
			}, 2)),
		ok("tspl: a 9 by 2 image as BITMAP bytes, a 0 bit printing", tsplGuide+"85", t, "label",
			label(100, 100, el("image", 4, 6, "image", checkerPNG)),
			tspl(100, 100, "GAP 24 dot,0 dot", "UTF-8", []string{"BITMAP 4,6,2,2,0,\x55\x7f\x2a\xff"}, 1)),
	)

	out = append(out,
		ok("epl: Spanish text in Windows 1252, the font chosen by height", eplGuide+"43", obj{"language": "epl", "encoding": "windows-1252"}, "label",
			label(400, 240, text(10, 20, `Año "5" €`, 40), text(10, 80, `C:\dir`, 24)),
			epl(400, "Q240,24", "I8,A,001", []string{"A10,20,0,3,2,2,N,\"A\xf1o \\\"5\\\" \x80\"", `A10,80,0,4,1,1,N,"C:\\dir"`}, 1)),
		ok("epl: code page 437 by default, rotated 90 degrees with a given width", eplGuide+"112", e, "label",
			label(400, 240, text(200, 20, "Niño", 24, "font", "2", "width", 20, "rotation", 90)),
			epl(400, "Q240,24", "I8,0,001", []string{"A200,20,1,2,2,2,N,\"Ni\xa4o\""}, 1)),
		ok("epl: Chinese in GBK with the Asian font 8, no I command", eplGuide+"31", obj{"language": "epl", "encoding": "gbk"}, "label",
			label(400, 240, text(10, 10, "中文 A", 24)),
			epl(400, "Q240,24", "", []string{"A10,10,0,8,1,1,N,\"\xd6\xd0\xce\xc4 A\""}, 1)),
		ok("epl: a centred block wrapped here, one A command a line", eplGuide+"43", e, "label",
			label(400, 240, text(0, 0, "Envio a Madrid hoy", 20, "font", "3", "block_width", 120, "max_lines", 3, "line_spacing", 2, "align", "center")),
			epl(400, "Q240,24", "I8,0,001", []string{`A18,0,0,3,1,1,N,"Envio a"`, `A0,22,0,3,1,1,N,"Madrid hoy"`}, 1)),
		ok("epl: bar codes: Code 128, Code 39 with its wide bar, EAN-13, UPC-A, ITF, Code 93, Codabar", eplGuide+"52", e, "label",
			label(800, 800,
				el("barcode", 10, 10, "symbology", "code128", "data", `A"B\1`, "height", 50),
				el("barcode", 10, 100, "symbology", "code39", "data", "ABC", "height", 50, "ratio", 2.5),
				el("barcode", 10, 200, "symbology", "ean-13", "data", "841234567890", "height", 50, "human_readable", false),
				el("barcode", 10, 300, "symbology", "upc-a", "data", "036000291452", "height", 50, "rotation", 90),
				el("barcode", 10, 400, "symbology", "itf", "data", "1234", "height", 50),
				el("barcode", 10, 500, "symbology", "code93", "data", "C93", "height", 50),
				el("barcode", 10, 600, "symbology", "codabar", "data", "A123B", "height", 50, "module", 3)),
			epl(800, "Q800,24", "I8,0,001", []string{
				`B10,10,0,1,2,2,50,B,"A\"B\\1"`, `B10,100,0,3,2,5,50,B,"ABC"`, `B10,200,0,E30,2,2,50,N,"841234567890"`,
				`B10,300,1,UA0,2,2,50,B,"03600029145"`, `B10,400,0,2,2,6,50,B,"1234"`, `B10,500,0,9,2,2,50,B,"C93"`,
				`B10,600,0,K,3,9,50,B,"A123B"`,
			}, 1)),
		bad("epl: GS1-128, whose data format the guide does not give", eplGuide+"52", e, "label",
			label(400, 200, el("barcode", 0, 0, "symbology", "gs1-128", "data", "(01)08412345678905", "height", 50)), problem("unsupported", 0, "gs1-128")),
		bad("epl: an EAN-13 narrow bar outside 2 to 4 dots", eplGuide+"52", e, "label",
			label(400, 200, el("barcode", 0, 0, "symbology", "ean-13", "data", "841234567890", "height", 50, "module", 1)), problem("unsupported", 0, "module")),
		ok("epl: QR Code, Data Matrix and PDF417 on black mark media", eplGuide+"83", obj{"language": "epl", "media": "mark", "gap": 20}, "label",
			label(600, 400,
				el("qr", 10, 10, "data", `say "hi"`, "module", 4, "ecc", "L"),
				el("datamatrix", 300, 10, "data", "DM-1", "module", 6),
				el("pdf417", 10, 250, "data", "PDF", "module", 3, "height", 9, "security", 2)),
			epl(600, "Q400,B20,0", "I8,0,001", []string{`b10,10,Q,m2,s4,eL,"say \"hi\""`, `b300,10,D,h6,"DM-1"`, `b10,250,P,590,150,f0,x3,y9,s2,"PDF"`}, 1)),
		ok("epl: box, filled box, lines and diagonal on continuous media, 4 copies", eplGuide+"168", obj{"language": "epl", "media": "continuous"}, "label",
			obj{"width": 400, "height": 300, "copies": 4, "elements": []obj{
				el("box", 5, 5, "width", 390, "height", 290, "thickness", 3),
				el("box", 20, 20, "width", 40, "height", 10, "thickness", 5),
				el("line", 20, 100, "x2", 300, "y2", 100, "thickness", 2),
				el("line", 20, 150, "x2", 120, "y2", 250, "thickness", 3),
			}},
			epl(400, "Q300,0", "I8,0,001", []string{"X5,5,3,395,295", "LO20,20,40,10", "LO20,100,280,2", "LS20,150,3,120,250"}, 4)),
		bad("epl: an ellipse, which EPL2 cannot draw", eplGuide+"168", e, "label",
			label(400, 300, el("ellipse", 0, 0, "width", 100, "height", 50)), problem("unsupported", 0, "ellipse")),
		ok("epl: a 9 by 2 image as GW bytes, a 0 bit printing", eplGuide+"110", e, "label",
			label(100, 100, el("image", 4, 6, "image", checkerPNG)),
			epl(100, "Q100,24", "I8,0,001", []string{"GW4,6,2,2,\x55\x7f\x2a\xff"}, 1)),
		bad("epl: an image wider than the label", eplGuide+"110", e, "label",
			label(8, 100, el("image", 4, 6, "image", checkerPNG)), problem("pixels", 0, "9x2")),
	)
	return out
}

var checkerPNG = pngGrey([][]byte{
	{0, 255, 0, 255, 0, 255, 0, 255, 0},
	{0, 0, 255, 0, 255, 0, 255, 0, 255},
})

func pngGrey(rows [][]byte) string {
	img := image.NewGray(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		copy(img.Pix[y*img.Stride:], row)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func receiptCases() []obj {
	none := obj{}
	text := func(s string, more ...any) obj {
		o := obj{"type": "text", "text": s}
		for k := 0; k+1 < len(more); k += 2 {
			o[fmt.Sprint(more[k])] = more[k+1]
		}
		return o
	}
	block := func(kind string, more ...any) obj {
		o := obj{"type": kind}
		for k := 0; k+1 < len(more); k += 2 {
			o[fmt.Sprint(more[k])] = more[k+1]
		}
		return o
	}
	receipt := func(blocks ...obj) obj { return obj{"blocks": blocks} }
	return []obj{
		ok("escpos: Spanish in code table 0 (PC437), centred, emphasized, double width and height", epson+"esc_lt.html", none, "receipt",
			receipt(text("Peñalara", "align", "center", "bold", true, "width_scale", 2, "height_scale", 2)),
			"\x1b@\x1bE\x01\x1d!\x11\x1ba\x01Pe\xa4alara\n"),
		ok("escpos: the euro sign from WPC1252, table 16", epson+"esc_lt.html", none, "receipt",
			receipt(text("Total: 3,50 €")), "\x1b@Total: 3,50 \x1bt\x10\x80\n"),
		ok("escpos: Greek from PC737, Cyrillic from PC866, Turkish from PC852", epson+"esc_lt.html", none, "receipt",
			receipt(text("Καλημέρα"), text("Привет"), text("Şişli")),
			"\x1b@\x1bt\x0e\x89\x98\xa2\x9e\xa3\xe2\xa8\x98\n\x1bt\x11\x8f\xe0\xa8\xa2\xa5\xe2\n\x1bt\x12\xb8i\xadli\n"),
		ok("escpos: Vietnamese from WPC1258, ê with a combining dot below", epson+"esc_lt.html", none, "receipt",
			receipt(text("Việt")), "\x1b@Vi\x1bt\x34\xea\xf2t\n"),
		ok("escpos: given code tables only", epson+"esc_lt.html", obj{"code_tables": []obj{{"table": 1, "encoding": "cp866"}}}, "receipt",
			receipt(text("Да")), "\x1b@\x1bt\x01\x84\xa0\n"),
		ok("escpos: Chinese in GB 18030 Kanji mode, left at the end of the receipt", epson+"fs_ampersand.html", obj{"multibyte": "gb18030"}, "receipt",
			receipt(text("小票 A")), "\x1b@\x1c&\xd0\xa1\xc6\xb1 A\n\x1c."),
		ok("escpos: Chinese and Spanish in one line, Kanji mode left for a code table character", epson+"fs_period.html", obj{"multibyte": "gb18030"}, "receipt",
			receipt(text("可乐 Peñalara")), "\x1b@\x1c&\xbf\xc9\xc0\xd6 Pe\x1c.\xa4alara\n"),
		ok("escpos: traditional Chinese in Big5 Kanji mode", epson+"fs_ampersand.html", obj{"multibyte": "big5"}, "receipt",
			receipt(text("發票")), "\x1b@\x1c&\xb5\x6f\xb2\xbc\n\x1c."),
		ok("escpos: Japanese in Shift JIS selected with FS C 1", epson+"fs_cc.html", obj{"multibyte": "shift_jis"}, "receipt",
			receipt(text("日本")), "\x1b@\x1cC\x01\x1c&\x93\xfa\x96\x7b\n\x1c."),
		ok("escpos: Korean in KS X 1001 (EUC-KR) Kanji mode", epson+"fs_ampersand.html", obj{"multibyte": "euc-kr"}, "receipt",
			receipt(text("한글")), "\x1b@\x1c&\xc7\xd1\xb1\xdb\n\x1c."),
		ok("escpos: UTF-8 selected with FS ( C function 48", epson+"fs_lparen_cc_fn48.html", obj{"multibyte": "utf-8"}, "receipt",
			receipt(text("中文 ñ")), "\x1b@\x1c(C\x02\x000\x02中文 ñ\n"),
		bad("escpos: Chinese without a multibyte encoding", epson+"esc_lt.html", none, "receipt",
			receipt(text("中")), problem("unencodable", 0, "中")),
		ok("escpos: Chinese without a multibyte encoding, replaced", epson+"esc_lt.html", obj{"unencodable": "replace"}, "receipt",
			receipt(text("A中B")), "\x1b@A?B\n"),
		bad("escpos: Arabic is not written yet", epson+"esc_lt.html", none, "receipt",
			receipt(text("مرحبا")), problem("script", 0, "م")),
		ok("escpos: a row with a wide-character cell and right-aligned cells on 58 mm paper", epson+"fs_ampersand.html",
			obj{"multibyte": "gb18030", "columns": 32}, "receipt",
			receipt(block("row", "cells", []obj{{"text": "可乐", "width": 20}, {"text": "x2", "width": 4, "align": "right"}, {"text": "3,50", "width": 8, "align": "right"}})),
			"\x1b@\x1c&\xbf\xc9\xc0\xd6"+strings.Repeat(" ", 16)+"  x2    3,50\n\x1c."),
		bad("escpos: a row wider than the line", epson+"esc_lt.html", obj{"columns": 32}, "receipt",
			receipt(block("row", "cells", []obj{{"text": "a", "width": 20}, {"text": "b", "width": 20}})), problem("pixels", 0, "cells")),
		ok("escpos: font B, 2-dot underline and reverse; words wrapped at 16 columns", epson+"gs_cb.html", obj{"columns": 16}, "receipt",
			receipt(text("Nota", "font", "b", "underline", 2, "reverse", true), text("uno dos tres cuatro", "font", "a")),
			"\x1b@\x1bM\x01\x1b-\x02\x1dB\x01Nota\n\x1bM\x00\x1b-\x00\x1dB\x00uno dos tres\ncuatro\n"),
		ok("escpos: Code 128 in code set C, in code set B with a brace, EAN-13 centred", epson+"gs_lk.html", none, "receipt",
			receipt(block("barcode", "symbology", "code128", "data", "12345678"), block("barcode", "symbology", "code128", "data", "AB{1"),
				block("barcode", "symbology", "ean-13", "data", "8412345678905", "height", 50, "module", 2, "human_readable", false, "align", "center")),
			"\x1b@\x1dH\x02\x1dh\x50\x1dw\x03\x1dkI\x06{C\x0c\x22\x38\x4e\n"+
				"\x1dH\x02\x1dh\x50\x1dw\x03\x1dkI\x07{BAB{{1\n"+
				"\x1ba\x01\x1dH\x00\x1dh\x32\x1dw\x02\x1dkC\x0c841234567890\n"),
		ok("escpos: a QR Code, model 2, module 6, level M, centred", epson+"gs_lparen_lk_fn180.html", none, "receipt",
			receipt(block("qr", "data", "https://example.com/r/1", "align", "center")),
			"\x1b@\x1ba\x01\x1d(k\x04\x001A2\x00\x1d(k\x03\x001C\x06\x1d(k\x03\x001E1\x1d(k\x1a\x001P0https://example.com/r/1\x1d(k\x03\x001Q0\n"),
		ok("escpos: a raster image, three feeds, a partial cut and the drawer on pin 5", epson+"gs_lv_0.html", none, "receipt",
			receipt(block("image", "image", checkerPNG), block("feed", "lines", 3), block("cut", "partial", true), block("drawer", "pin", 5)),
			"\x1b@\x1dv0\x00\x02\x00\x02\x00\xaa\x80\xd5\x00\x1bd\x03\x1dVB\x00\x1bp\x01\x19\xfa"),
		bad("escpos: a bar code module outside 2 to 6, a QR Code without data, an empty text", epson+"gs_lw.html", none, "receipt",
			receipt(block("barcode", "symbology", "code39", "data", "A1", "module", 7), block("qr"), text("")),
			problem("unsupported", 0, "module"), problem("missing", 1, "data"), problem("missing", 2, "text")),
	}
}

func renderCases() []obj {
	page := func(w, h int) obj { return obj{"width": w, "height": h} }
	good := func(note, source string, params obj, data string, pages ...obj) obj {
		return obj{"note": note, "source": source, "params": params, "value": b64(data), "valid": true, "problems": []any{}, "pages": pages}
	}
	unreadable := func(note, source string, params obj, value string) obj {
		return obj{"note": note, "source": source, "params": params, "value": value, "valid": false, "problems": []obj{{"problem": "unreadable"}}, "pages": []any{}}
	}
	z := obj{"language": "zpl"}
	return []obj{
		good("zpl: ^PW and ^LL give the page", zplGuide+"329", z,
			zpl(400, 200, "Y", "^FO10,20^A0N,30,30^FDSeñor Muñoz^FS\n^BY2,3.0,60\n^FO10,80^BCN,60,Y,N,N,A^FDABC-123^FS\n", 1), page(400, 200)),
		good("zpl: text, Code 128, QR Code in byte mode, box, line and EAN-13 as generateLabel writes them", zplGuide+"329", z,
			zpl(600, 400, "Y", "^FO20,20^A0N,40,40^FDHola, señor Muñoz^FS\n^FO20,70^A0N,30,30^FDPrice: 12,50 €^FS\n"+
				"^BY2,3.0,80\n^FO20,120^BCN,80,Y,N,N,A^FDABC-12345^FS\n^FO380,20^BQN,2,5,M^FDMM,B0026https://example.com/中文^FS\n"+
				"^FO5,5^GB590,390,3,B,0^FS\n^FO20,250^GB560,2,2,B,0^FS\n^BY2,3.0,60\n^FO20,270^BEN,60,Y,N^FD400638133393^FS\n", 1),
			page(600, 400)),
		good("zpl: without ^PW and ^LL the page is 4 by 6 inches", zplGuide+"294", z, "^XA^FO50,50^A0N,40,40^FDShip to^FS^XZ", page(812, 1218)),
		good("zpl: 300 dpi, two formats are two pages, ^PQ copies one", zplGuide+"324", obj{"language": "zpl", "dpi": 300, "width": 600, "height": 300},
			"^XA^FO10,10^A0N,40,40^FDuno^FS^PQ5^XZ^XA^FO10,10^A0N,40,40^FDdos^FS^XZ", page(600, 300), page(600, 300)),
		good("tspl: SIZE in dots gives the page", tsplGuide+"19", obj{"language": "tspl"},
			tspl(400, 240, "GAP 24 dot,0 dot", "UTF-8", []string{`TEXT 10,10,"3",0,1,1,"Hola"`, `BARCODE 10,60,"128",60,2,0,2,2,"ABC-123"`}, 1), page(400, 240)),
		good("epl: q and Q give the page", eplGuide+"137", obj{"language": "epl"},
			epl(400, "Q240,24", "I8,0,001", []string{`A10,10,0,3,1,1,N,"Hola"`, `B10,60,0,1,2,2,60,B,"ABC-123"`}, 1), page(400, 240)),
		good("escpos: two lines at the default line spacing of 1/6 inch on 72 mm of paper", epson+"esc_2.html", obj{"language": "escpos"},
			"\x1b@Hola\nAdi\xa2s\n", page(576, 68)),
		unreadable("zpl: data without a label format", zplGuide+"370", z, b64("hello")),
		unreadable("zpl: not base64", zplGuide+"370", z, "%%%"),
		unreadable("escpos: nothing printable", epson+"esc_atsign.html", obj{"language": "escpos"}, b64("\x1b@")),
	}
}
