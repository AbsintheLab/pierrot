package compiler

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

const inkscapeSVG = `<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!-- Created with Inkscape -->
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">
<svg
   xmlns:dc="http://purl.org/dc/elements/1.1/"
   xmlns:cc="http://creativecommons.org/ns#"
   xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"
   xmlns:svg="http://www.w3.org/2000/svg"
   xmlns="http://www.w3.org/2000/svg"
   xmlns:xlink="http://www.w3.org/1999/xlink"
   xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"
   xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape"
   width="100" height="100" viewBox="0 0 100 100"
   inkscape:version="1.2" sodipodi:docname="logo.svg">
  <metadata id="metadata1">
    <rdf:RDF><cc:Work rdf:about=""><dc:format>image/svg+xml</dc:format></cc:Work></rdf:RDF>
  </metadata>
  <sodipodi:namedview
     id="namedview1" pagecolor="#ffffff" inkscape:zoom="2">
    <inkscape:grid type="xygrid" id="grid1" />
  </sodipodi:namedview>
  <title>Brand logo</title>
  <defs id="defs1">
    <linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#f00"/></linearGradient>
  </defs>
  <path
     inkscape:label="forma"
     d="M 10 10
        L 90 10 L 90 90 Z"
     fill="url(#g)" />
  <use xlink:href="#g" />
</svg>
`

func TestMinifySVG(t *testing.T) {
	out := string(minifySVG([]byte(inkscapeSVG)))
	if len(out) >= len(inkscapeSVG)*7/10 {
		t.Errorf("should shrink a lot: %d -> %d", len(inkscapeSVG), len(out))
	}
	for _, bad := range []string{"<?xml", "<!DOCTYPE", "<!--", "inkscape", "sodipodi", "metadata", "rdf", "xmlns:dc", "xmlns:cc"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q left over: %s", bad, out)
		}
	}
	for _, keep := range []string{`xmlns="http://www.w3.org/2000/svg"`, `xmlns:xlink=`, "<title>Brand logo</title>", `viewBox="0 0 100 100"`, `fill="url(#g)"`, `<use xlink:href="#g"`, `stop-color="#f00"`} {
		if !strings.Contains(out, keep) {
			t.Errorf("lost %q: %s", keep, out)
		}
	}
	if !wellFormedXML([]byte(out)) {
		t.Errorf("the result has to be valid XML: %s", out)
	}
}

func TestMinifySVGKeepsWhatCouldChangeTheDrawing(t *testing.T) {

	text := `<svg xmlns="http://www.w3.org/2000/svg">  <!-- c -->  <text><tspan>a</tspan> <tspan>b</tspan></text>  </svg>`
	if out := string(minifySVG([]byte(text))); !strings.Contains(out, "</tspan> <tspan>") {
		t.Errorf("the space between tspans has to stay: %s", out)
	}

	used := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape"><g inkscape:label="x" /><inkscape:custom/></svg>`
	_ = minifySVG([]byte(used))

	script := `<svg xmlns="http://www.w3.org/2000/svg"><script>var a = "<!-- x -->";</script> <!-- real --> </svg>`
	if out := string(minifySVG([]byte(script))); !strings.Contains(out, "<!-- x -->") {
		t.Errorf("a comment inside a script cannot be removed: %s", out)
	}
}

func TestMinifySVGLeavesInvalidOrOtherInputAlone(t *testing.T) {
	for name, in := range map[string]string{
		"not svg":         "<html><body>oi</body></html>",
		"broken xml":      `<svg xmlns="http://www.w3.org/2000/svg"><g></svg>`,
		"HTML entity":     `<svg xmlns="http://www.w3.org/2000/svg"><text>a&nbsp;b</text></svg>`,
		"DOCTYPE entity":  `<!DOCTYPE svg [<!ENTITY a "b">]><svg xmlns="http://www.w3.org/2000/svg">&a;</svg>`,
		"already minimal": `<svg xmlns="http://www.w3.org/2000/svg"/>`,
	} {
		if out := minifySVG([]byte(in)); string(out) != in {
			t.Errorf("%s: should stay as it is: %s", name, out)
		}
	}
	bom := "\xef\xbb\xbf" + inkscapeSVG
	if out := minifySVG([]byte(bom)); len(out) >= len(bom) || strings.HasPrefix(string(out), "\xef\xbb\xbf") {
		t.Errorf("with a BOM it should also minify and drop the BOM")
	}
}

func testPNG(t *testing.T, level png.CompressionLevel) (data []byte, img image.Image) {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 96, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			im.SetNRGBA(x, y, color.NRGBA{uint8(x * 2), uint8(y * 2), uint8((x + y) % 7 * 30), uint8(255 - x)})
		}
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: level}).Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), im
}

func addChunk(data []byte, name string, payload []byte) []byte {
	chunk := make([]byte, 0, 12+len(payload))
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(len(payload)))
	chunk = append(chunk, name...)
	chunk = append(chunk, payload...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(append([]byte(name), payload...)))
	out := append([]byte{}, data[:33]...)
	out = append(out, chunk...)
	return append(out, data[33:]...)
}

func TestRecompressPNGIsLossless(t *testing.T) {
	data, want := testPNG(t, png.NoCompression)
	out := recompressPNG(data)
	if len(out) >= len(data) {
		t.Fatalf("an uncompressed PNG should shrink: %d -> %d", len(data), len(out))
	}
	got, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	b := want.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r1, g1, b1, a1 := want.At(x, y).RGBA()
			r2, g2, b2, a2 := got.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				t.Fatalf("pixel (%d,%d) changed", x, y)
			}
		}
	}
}

func TestRecompressPNGLeavesColorProfilesAndAnimationAlone(t *testing.T) {
	data, _ := testPNG(t, png.NoCompression)
	for _, chunk := range []string{"iCCP", "cICP", "gAMA", "cHRM", "acTL"} {
		with := addChunk(data, chunk, []byte("xxxx"))
		if out := recompressPNG(with); !bytes.Equal(out, with) {
			t.Errorf("a PNG with %s cannot be re-encoded", chunk)
		}
	}
	if out := recompressPNG([]byte("not a png")); string(out) != "not a png" {
		t.Error("another format stays as it is")
	}

	best, _ := testPNG(t, png.BestCompression)
	if out := recompressPNG(best); len(out) > len(best) {
		t.Errorf("never returns a larger file: %d -> %d", len(best), len(out))
	}
}

func TestBuildOptimizesAssetImagesOnlyWithMinify(t *testing.T) {
	raw, _ := testPNG(t, png.NoCompression)
	for _, minify := range []bool{true, false} {
		root := t.TempDir()
		for name, content := range siteWith(`.x{margin:0}`, `<p>oi</p>`, nil) {
			p := filepath.Join(root, name)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(content), 0o644)
		}
		os.MkdirAll(filepath.Join(root, "src", "assets"), 0o755)
		os.WriteFile(filepath.Join(root, "src", "assets", "logo.svg"), []byte(inkscapeSVG), 0o644)
		os.WriteFile(filepath.Join(root, "src", "assets", "foto.png"), raw, 0o644)

		s := &entities.Settings{}
		s.Prd.Minify = minify
		p, d := Load(root, s)
		d = append(d, Analyze(p)...)
		if len(d) > 0 {
			t.Fatal(d)
		}
		res, d := Build(p)
		if len(d) > 0 {
			t.Fatal(d)
		}
		files := outputsNamed(res, "assets")
		if minify && (len(files["logo.svg"]) >= len(inkscapeSVG) || len(files["foto.png"]) >= len(raw)) {
			t.Errorf("with minify the images should shrink: svg %d, png %d", len(files["logo.svg"]), len(files["foto.png"]))
		}
		if !minify && (string(files["logo.svg"]) != inkscapeSVG || !bytes.Equal(files["foto.png"], raw)) {
			t.Error("without minify the images stay as they are")
		}
	}
}
