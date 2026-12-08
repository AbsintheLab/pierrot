package compiler

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"image/png"
	"io"
	"regexp"
	"strings"
)

var (
	reSVGProlog     = regexp.MustCompile(`(?s)^\s*(?:<\?xml[^>]*\?>\s*)?`)
	reSVGDoctype    = regexp.MustCompile(`(?is)<!DOCTYPE[^>\[]*>`)
	reSVGComment    = regexp.MustCompile(`(?s)<!--.*?-->`)
	reSVGMetadata   = regexp.MustCompile(`(?s)<metadata\b.*?</metadata>`)
	reSVGNamedView  = regexp.MustCompile(`(?s)<sodipodi:namedview\b[^>]*>.*?</sodipodi:namedview>`)
	reSVGEditorEl   = regexp.MustCompile(`<(?:sodipodi|inkscape):[\w-]+\b[^>]*/>`)
	reSVGEditorAttr = regexp.MustCompile(`\s(?:inkscape|sodipodi):[\w-]+\s*=\s*(?:"[^"]*"|'[^']*')`)
	reSVGDataName   = regexp.MustCompile(`\sdata-name\s*=\s*(?:"[^"]*"|'[^']*')`)
	reSVGTag        = regexp.MustCompile(`<[^<>]*>`)
	reSVGBetween    = regexp.MustCompile(`>\s+<`)
	reSpaceRun      = regexp.MustCompile(`\s+`)
)

var editorNamespaces = []string{"inkscape", "sodipodi", "dc", "cc", "rdf", "serif"}

func wellFormedXML(b []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		if _, err := d.Token(); err == io.EOF {
			return true
		} else if err != nil {
			return false
		}
	}
}

// minifySVG strips what editors leave in SVG files and browsers never use: the
// XML prolog and doctype, comments (unless the file has a <script>, whose text
// could hold something that looks like one), <metadata>, Inkscape and
// Sodipodi elements and attributes, data-name attributes and namespace
// declarations nothing refers to anymore. Whitespace between tags goes away
// unless the file has <text> or xml:space, where it can be visible, and runs
// of spaces inside tags shrink to one. A file with entities or that is not
// well-formed XML comes back untouched, and so does any result that is not
// smaller or no longer parses.
func minifySVG(in []byte) []byte {
	s := strings.TrimPrefix(string(in), "\xef\xbb\xbf")
	if !strings.Contains(s, "<svg") || strings.Contains(s, "<!ENTITY") || !wellFormedXML([]byte(s)) {
		return in
	}
	s = reSVGProlog.ReplaceAllString(s, "")
	s = reSVGDoctype.ReplaceAllString(s, "")
	if !strings.Contains(s, "<script") {
		s = reSVGComment.ReplaceAllString(s, "")
	}
	s = reSVGMetadata.ReplaceAllString(s, "")
	s = reSVGNamedView.ReplaceAllString(s, "")
	s = reSVGEditorEl.ReplaceAllString(s, "")
	s = reSVGEditorAttr.ReplaceAllString(s, "")
	s = reSVGDataName.ReplaceAllString(s, "")
	for _, p := range editorNamespaces {
		decl := regexp.MustCompile(`\sxmlns:` + p + `\s*=\s*(?:"[^"]*"|'[^']*')`)
		without := decl.ReplaceAllString(s, "")
		if !strings.Contains(without, "<"+p+":") && !strings.Contains(without, " "+p+":") {
			s = without
		}
	}

	if !strings.Contains(s, "<text") && !strings.Contains(s, "xml:space") {
		s = reSVGBetween.ReplaceAllString(s, "><")
	}
	s = reSVGTag.ReplaceAllStringFunc(s, func(tag string) string {
		if strings.HasPrefix(tag, "<!") || strings.HasPrefix(tag, "<?") {
			return tag
		}
		return reSpaceRun.ReplaceAllString(tag, " ")
	})
	s = strings.TrimSpace(s)

	out := []byte(s)
	if len(out) >= len(in) || !wellFormedXML(out) {
		return in
	}
	return out
}

var pngKeepChunks = map[string]bool{"iCCP": true, "cICP": true, "gAMA": true, "cHRM": true, "acTL": true}

func pngHasChunk(data []byte, names map[string]bool) bool {
	if len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
		return true
	}
	for i := 8; i+8 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[i : i+4]))
		if names[string(data[i+4:i+8])] {
			return true
		}
		i += 12 + n
		if n < 0 || i > len(data) {
			return true
		}
	}
	return false
}

// recompressPNG re-encodes a PNG at Go's best compression and keeps the result
// only when it is smaller. Files with color management or animation chunks
// (iCCP, cICP, gAMA, cHRM, acTL) are left alone, because Go's encoder drops
// those chunks and the image would look different or stop moving. Anything
// that does not decode as PNG comes back as it was. The builder only calls it
// for files in assets/, and only when minify is on.
func recompressPNG(in []byte) []byte {
	if pngHasChunk(in, pngKeepChunks) {
		return in
	}
	img, err := png.Decode(bytes.NewReader(in))
	if err != nil {
		return in
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if enc.Encode(&buf, img) != nil || buf.Len() >= len(in) {
		return in
	}
	return buf.Bytes()
}
