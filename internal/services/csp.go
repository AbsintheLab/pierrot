package services

import (
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

type cspInput struct {
	tree       []*entities.Node
	css        string
	connect    bool
	tauri      bool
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
	reOrigin       = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]+)?$`)
	reCSSImport    = regexp.MustCompile(`@import\s*(?:url\(\s*)?["']?(https?://[^/"')\s]+)`)
	reCSSURL       = regexp.MustCompile(`url\(\s*["']?(https?://[^/)"'\s]+)`)
	selfOrURL      = func(v string) string {
		v = strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(v, "data:"):
			return "data:"
		case strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://"):
			if u, err := url.Parse(v); err == nil {
				if o := u.Scheme + "://" + u.Host; reOrigin.MatchString(o) {
					return o
				}
			}
			return "https:"
		case strings.HasPrefix(v, "//"):
			return "https:"
		}
		return "'self'"
	}
)

func sha256Source(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func buildCSP(in cspInput) string {
	dirs := map[string]map[string]bool{}
	add := func(dir string, srcs ...string) {
		if dirs[dir] == nil {
			dirs[dir] = map[string]bool{}
		}
		for _, s := range srcs {
			dirs[dir][s] = true
		}
	}
	styleAttr := false

	attrSrc := func(dir string, a entities.Attr) {
		if a.Kind == entities.AttrStatic {
			add(dir, selfOrURL(a.Literal()))
			return
		}
		add(dir, "'self'", "https:")
	}

	walkNodes(in.tree, func(n *entities.Node) {
		if n.Kind != entities.NodeElement {
			return
		}
		tag := strings.ToLower(n.Tag)
		var attrs = map[string]entities.Attr{}
		for _, a := range n.Attrs {
			attrs[strings.ToLower(a.Name)] = a
		}
		if _, ok := attrs["style"]; ok {
			styleAttr = true
		}
		switch tag {
		case "img":
			if a, ok := attrs["src"]; ok {
				attrSrc("img-src", a)
			}
			if _, ok := attrs["srcset"]; ok {
				add("img-src", "'self'", "https:")
			}
		case "source":
			add("img-src", "'self'")
			add("media-src", "'self'")
			if a, ok := attrs["src"]; ok {
				attrSrc("media-src", a)
			}
			if _, ok := attrs["srcset"]; ok {
				add("img-src", "'self'", "https:")
			}
		case "video", "audio", "track":
			add("media-src", "'self'")
			if a, ok := attrs["src"]; ok {
				attrSrc("media-src", a)
			}
			if a, ok := attrs["poster"]; ok {
				attrSrc("img-src", a)
			}
		case "iframe", "embed":
			if a, ok := attrs["src"]; ok {
				attrSrc("frame-src", a)
			} else {
				add("frame-src", "'self'")
			}
		case "form":
			if a, ok := attrs["action"]; ok {
				attrSrc("form-action", a)
			} else {
				add("form-action", "'self'")
			}
		case "input":
			if t, ok := attrs["type"]; ok && strings.EqualFold(t.Literal(), "image") {
				add("img-src", "'self'")
			}
		case "link":
			rel := strings.ToLower(attrs["rel"].Literal())
			a, ok := attrs["href"]
			if !ok {
				break
			}
			switch {
			case strings.Contains(rel, "stylesheet"):
				attrSrc("style-src", a)
				if selfOrURL(a.Literal()) != "'self'" {
					add("font-src", "https:")
				}
			case strings.Contains(rel, "icon"):
				attrSrc("img-src", a)
			}
		}
	})

	if in.icon {
		add("img-src", "'self'")
	}
	if in.noIcon {
		add("img-src", "data:")
	}

	external := func(origin string) {
		if !reOrigin.MatchString(origin) {
			return
		}
		add("style-src", origin)
		if origin == "https://fonts.googleapis.com" {
			add("font-src", "https://fonts.gstatic.com")
		} else {
			add("font-src", "https:")
		}
	}
	for _, m := range reCSSImport.FindAllStringSubmatch(in.css, -1) {
		external(m[1])
	}
	for _, l := range in.cssLinks {
		if o := selfOrURL(l); strings.HasPrefix(o, "https://") {
			external(o)
		}
	}

	noFonts := reFontFaceRule.ReplaceAllString(in.css, "")
	if strings.Contains(noFonts, "url(") {
		add("img-src", "'self'", "data:")
		for _, m := range reCSSURL.FindAllStringSubmatch(noFonts, -1) {
			add("img-src", m[1])
		}
	}
	for _, rule := range reFontFaceRule.FindAllString(in.css, -1) {
		add("font-src", "'self'")
		if strings.Contains(rule, "url(data:") {
			add("font-src", "data:")
		}
		for _, m := range reCSSURL.FindAllStringSubmatch(rule, -1) {
			add("font-src", m[1])
		}
	}
	if in.connect {
		add("connect-src", "'self'")
	}
	if in.tauri {
		add("connect-src", "ipc:", "http://ipc.localhost")
	}
	for _, s := range in.connectSrc {
		if s = strings.TrimSpace(s); s != "" {
			add("connect-src", s)
		}
	}
	if in.imgJS {
		add("img-src", "'self'", "data:")
	}
	for _, s := range in.scriptSrc {
		add("script-src", s)
	}
	for _, s := range in.styleSrc {
		add("style-src", s)
	}
	if styleAttr {
		add("style-src-attr", "'unsafe-inline'")
	}

	order := []string{"script-src", "style-src", "style-src-attr", "img-src", "font-src", "media-src", "frame-src", "connect-src", "form-action"}
	parts := []string{"default-src 'none'", "base-uri 'none'"}
	for _, d := range order {
		set := dirs[d]
		if len(set) == 0 {
			continue
		}
		srcs := make([]string, 0, len(set))
		for s := range set {
			srcs = append(srcs, s)
		}
		sort.Strings(srcs)
		parts = append(parts, d+" "+strings.Join(srcs, " "))
	}
	return strings.Join(parts, ";")
}

var (
	reNetJS = regexp.MustCompile(`\b(fetch|XMLHttpRequest|WebSocket|EventSource|sendBeacon)\b`)
	reImgJS = regexp.MustCompile(`\bImage\b|\.src\b|createElement\(\s*["']img`)

	reNpmJS = regexp.MustCompile(`\b(?:from|import)\s*["'][^/."'][^"']*["']`)
)

var reTauriJS = regexp.MustCompile(`\btauri\.Invoke\(`)

func jsCaps(code string) (connect, img bool) {
	if reNpmJS.MatchString(code) {
		return true, true
	}
	return reNetJS.MatchString(code), reImgJS.MatchString(code)
}
