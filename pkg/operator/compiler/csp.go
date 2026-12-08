package compiler

import (
	"crypto/sha256"
	"encoding/base64"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

type cspInput struct {
	tree       []*entities.Node
	css        string
	connect    bool
	connectSrc []string
	imgJS      bool
	icon       bool
	noIcon     bool
	cssLinks   []string
	scriptSrc  []string
	styleSrc   []string
}

var (
	reFontFaceRule = regexp.MustCompile(`(?s)@font-face\s*\{[^}]*\}`)
	reOrigin       = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:\d+)?$`)
	reCSSImport    = regexp.MustCompile(`@import\s*(?:url\(\s*)?["']?(https?://[^/"')\s]+)`)
	reCSSURL       = regexp.MustCompile(`url\(\s*["']?(https?://[^/)"'\s]+)`)
)

func selfOrURL(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case strings.HasPrefix(v, "data:"):
		return srcData
	case strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://"):
		if u, err := url.Parse(v); err == nil {
			if o := u.Scheme + "://" + u.Host; reOrigin.MatchString(o) {
				return o
			}
		}
		return srcHTTPS
	case strings.HasPrefix(v, "//"):
		return srcHTTPS
	}
	return srcSelf
}

const (
	srcSelf  = "'self'"
	srcHTTPS = "https:"
	srcData  = "data:"
)

const (
	dirImg     = "img-src"
	dirStyle   = "style-src"
	dirMedia   = "media-src"
	dirFont    = "font-src"
	dirConnect = "connect-src"
)

func sha256Source(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// buildCSP writes the Content-Security-Policy of one page. It starts from
// default-src 'none' and base-uri 'none' and opens only what the page is seen
// to use: the sources of img, video, audio, iframe, form and link tags in the
// template, the @import, url() and @font-face sources of its CSS, connect-src
// when its JavaScript makes requests (plus prd.connectSrc), and the hashes of
// its inline scripts and styles. A src written as an expression cannot be
// known at build time, so it opens 'self' and any https origin. Inline style
// attributes need style-src-attr 'unsafe-inline', the only unsafe source the
// compiler ever adds.
func buildCSP(in cspInput) string {
	d := cspDirs{}
	styleAttr := false
	walkNodes(in.tree, func(n *entities.Node) {
		if n.Kind != entities.NodeElement {
			return
		}
		attrs := map[string]entities.Attr{}
		for _, a := range n.Attrs {
			attrs[strings.ToLower(a.Name)] = a
		}
		if _, ok := attrs[attrStyle]; ok {
			styleAttr = true
		}
		d.element(strings.ToLower(n.Tag), attrs)
	})
	if in.icon {
		d.add(dirImg, srcSelf)
	}
	if in.noIcon {
		d.add(dirImg, srcData)
	}
	d.cssSources(in.css, in.cssLinks)
	d.connect(in.connect, in.connectSrc)
	if in.imgJS {
		d.add(dirImg, srcSelf, srcData)
	}
	d.add("script-src", in.scriptSrc...)
	d.add(dirStyle, in.styleSrc...)
	if styleAttr {
		d.add("style-src-attr", "'unsafe-inline'")
	}
	return d.policy()
}

type cspDirs map[string]map[string]bool

func (d cspDirs) add(dir string, srcs ...string) {
	if d[dir] == nil {
		d[dir] = map[string]bool{}
	}
	for _, s := range srcs {
		d[dir][s] = true
	}
}

func (d cspDirs) attrSrc(dir string, a entities.Attr) {
	if a.Kind == entities.AttrStatic {
		d.add(dir, selfOrURL(a.Literal()))
		return
	}
	d.add(dir, srcSelf, srcHTTPS)
}

func (d cspDirs) optSrc(dir string, attrs map[string]entities.Attr, name string) {
	if a, ok := attrs[name]; ok {
		d.attrSrc(dir, a)
	}
}

func (d cspDirs) srcOrSelf(dir string, attrs map[string]entities.Attr, name string) {
	if a, ok := attrs[name]; ok {
		d.attrSrc(dir, a)
		return
	}
	d.add(dir, srcSelf)
}

func (d cspDirs) srcset(attrs map[string]entities.Attr) {
	if _, ok := attrs["srcset"]; ok {
		d.add(dirImg, srcSelf, srcHTTPS)
	}
}

func (d cspDirs) element(tag string, attrs map[string]entities.Attr) {
	switch tag {
	case "img":
		d.optSrc(dirImg, attrs, "src")
		d.srcset(attrs)
	case "source":
		d.add(dirImg, srcSelf)
		d.add(dirMedia, srcSelf)
		d.optSrc(dirMedia, attrs, "src")
		d.srcset(attrs)
	case "video", "audio", "track":
		d.add(dirMedia, srcSelf)
		d.optSrc(dirMedia, attrs, "src")
		d.optSrc(dirImg, attrs, "poster")
	case "iframe", "embed":
		d.srcOrSelf("frame-src", attrs, "src")
	case "form":
		d.srcOrSelf("form-action", attrs, "action")
	case "input":
		if t, ok := attrs["type"]; ok && strings.EqualFold(t.Literal(), "image") {
			d.add(dirImg, srcSelf)
		}
	case "link":
		d.link(attrs)
	}
}

func (d cspDirs) link(attrs map[string]entities.Attr) {
	a, ok := attrs["href"]
	if !ok {
		return
	}
	rel := strings.ToLower(attrs["rel"].Literal())
	switch {
	case strings.Contains(rel, "stylesheet"):
		d.attrSrc(dirStyle, a)
		if selfOrURL(a.Literal()) != srcSelf {
			d.add(dirFont, srcHTTPS)
		}
	case strings.Contains(rel, "icon"):
		d.attrSrc(dirImg, a)
	}
}

func (d cspDirs) cssSources(css string, links []string) {
	for _, m := range reCSSImport.FindAllStringSubmatch(css, -1) {
		d.external(m[1])
	}
	for _, l := range links {
		if o := selfOrURL(l); strings.HasPrefix(o, "https://") {
			d.external(o)
		}
	}
	noFonts := reFontFaceRule.ReplaceAllString(css, "")
	if strings.Contains(noFonts, "url(") {
		d.add(dirImg, srcSelf, srcData)
		for _, m := range reCSSURL.FindAllStringSubmatch(noFonts, -1) {
			d.add(dirImg, m[1])
		}
	}
	for _, rule := range reFontFaceRule.FindAllString(css, -1) {
		d.add(dirFont, srcSelf)
		if strings.Contains(rule, "url(data:") {
			d.add(dirFont, srcData)
		}
		for _, m := range reCSSURL.FindAllStringSubmatch(rule, -1) {
			d.add(dirFont, m[1])
		}
	}
}

func (d cspDirs) external(origin string) {
	if !reOrigin.MatchString(origin) {
		return
	}
	d.add(dirStyle, origin)
	if origin == "https://fonts.googleapis.com" {
		d.add(dirFont, "https://fonts.gstatic.com")
	} else {
		d.add(dirFont, srcHTTPS)
	}
}

func (d cspDirs) connect(self bool, extra []string) {
	if self {
		d.add(dirConnect, srcSelf)
	}
	for _, s := range extra {
		if s = strings.TrimSpace(s); s != "" {
			d.add(dirConnect, s)
		}
	}
}

var cspOrder = []string{"script-src", dirStyle, "style-src-attr", dirImg, dirFont, dirMedia, "frame-src", dirConnect, "form-action"}

func (d cspDirs) policy() string {
	parts := []string{"default-src 'none'", "base-uri 'none'"}
	for _, dir := range cspOrder {
		if set := d[dir]; len(set) > 0 {
			parts = append(parts, dir+" "+strings.Join(slices.Sorted(maps.Keys(set)), " "))
		}
	}
	return strings.Join(parts, ";")
}

var (
	reNetJS = regexp.MustCompile(`\b(fetch|XMLHttpRequest|WebSocket|EventSource|sendBeacon)\b`)
	reImgJS = regexp.MustCompile(`\bImage\b|\.src\b|createElement\(\s*["']img`)

	reNpmJS = regexp.MustCompile(`\b(?:from|import)\s*["'][^/."'][^"']*["']`)
)

func jsCaps(code string) (connect, img bool) {
	if reNpmJS.MatchString(code) {
		return true, true
	}
	return reNetJS.MatchString(code), reImgJS.MatchString(code)
}
