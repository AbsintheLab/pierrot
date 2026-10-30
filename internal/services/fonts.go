package services

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

const fontUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

const (
	googleCSSHost  = "fonts.googleapis.com"
	googleFontHost = "fonts.gstatic.com"
	maxFontCSS     = 512 << 10
	maxFontFile    = 2 << 20
)

var fontFetch = httpFontFetch

func allowedFontHost(u *url.URL) bool {
	return u.Scheme == "https" && (u.Host == googleCSSHost || u.Host == googleFontHost)
}

func httpFontFetch(rawURL string, maxBytes int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || !allowedFontHost(u) {
		return nil, fmt.Errorf("endereço não permitido: %s", rawURL)
	}
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || !allowedFontHost(req.URL) {
				return fmt.Errorf("redirecionamento não permitido para %s", req.URL.Host)
			}
			return nil
		},
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fontUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("resposta maior que %d bytes", maxBytes)
	}
	return data, nil
}

func (b *builder) cachedFetch(rawURL string, maxBytes int64) ([]byte, error) {
	sum := sha256.Sum256([]byte(rawURL))
	dir, dirErr := utils.FontCacheDir()
	path := filepath.Join(dir, hex.EncodeToString(sum[:]))
	if dirErr == nil {
		if data, err := os.ReadFile(path); err == nil {
			return data, nil
		}
	}
	data, err := fontFetch(rawURL, maxBytes)
	if err != nil {
		return nil, err
	}
	if dirErr == nil && os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		os.WriteFile(path, data, 0o644)
	}
	return data, nil
}

type fontFace struct {
	subset string
	block  string
}

var (
	reFontFaceBlock = regexp.MustCompile(`(?s)(?:/\*\s*([\w\[\]-]+)\s*\*/\s*)?(@font-face\s*\{[^}]*\})`)
	reFaceSrc       = regexp.MustCompile(`url\((https://[^)\s]+)\)(?:\s*format\([^)]*\))?`)
	reUnicodeRange  = regexp.MustCompile(`unicode-range\s*:\s*([^;}]+)`)
)

func parseFontFaces(css string) []fontFace {
	var out []fontFace
	for _, m := range reFontFaceBlock.FindAllStringSubmatch(css, -1) {
		out = append(out, fontFace{subset: m[1], block: m[2]})
	}
	return out
}

func rangeHasAny(spec string, known map[rune]bool) bool {
	for _, tok := range strings.Split(spec, ",") {
		tok = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(tok), "U+"), "u+"))
		if tok == "" {
			continue
		}
		loS, hiS := tok, tok
		if strings.Contains(tok, "?") {
			loS, hiS = strings.ReplaceAll(tok, "?", "0"), strings.ReplaceAll(tok, "?", "F")
		} else if a, b, ok := strings.Cut(tok, "-"); ok {
			loS, hiS = a, b
		}
		lo, err1 := strconv.ParseInt(loS, 16, 32)
		hi, err2 := strconv.ParseInt(hiS, 16, 32)
		if err1 != nil || err2 != nil {
			return true
		}
		for r := range known {
			if int64(r) >= lo && int64(r) <= hi {
				return true
			}
		}
	}
	return false
}

func (f fontFace) wanted(known map[rune]bool) bool {
	if f.subset == "" || f.subset == "latin" {
		return true
	}
	m := reUnicodeRange.FindStringSubmatch(f.block)
	return m == nil || rangeHasAny(m[1], known)
}

func (b *builder) selfHostFonts(css, knownText string) string {
	known := map[rune]bool{}
	for _, r := range knownText {
		if r > 0x7f {
			known[r] = true
		}
	}
	return reGoogleImport.ReplaceAllStringFunc(css, func(stmt string) string {
		m := reGoogleImport.FindStringSubmatch(stmt)
		out, err := b.hostOne(m[1], known)
		if err != nil {
			b.warn("não consegui hospedar as fontes de %s (%v); o site vai carregá-las do Google", m[1], err)
			return stmt
		}
		return out
	})
}

func (b *builder) hostOne(cssURL string, known map[rune]bool) (string, error) {
	u, err := url.Parse(cssURL)
	if err != nil || u.Scheme != "https" || u.Host != googleCSSHost {
		return "", fmt.Errorf("endereço não permitido")
	}
	body, err := b.fetchFontCSS(cssURL)
	if err != nil {
		return "", err
	}
	faces := parseFontFaces(body)
	if len(faces) == 0 {
		return "", fmt.Errorf("resposta sem @font-face")
	}
	var chosen []fontFace
	for _, f := range faces {
		if f.wanted(known) && !b.skipItalic(f.block) {
			chosen = append(chosen, f)
		}
	}
	if len(chosen) == 0 {
		chosen = faces
	}

	count := map[string]int{}
	for _, f := range chosen {
		count[faceKey(f.block)]++
	}

	var out strings.Builder
	for _, f := range chosen {
		src := reFaceSrc.FindStringSubmatch(f.block)
		if src == nil {
			return "", fmt.Errorf("@font-face sem url")
		}
		fu, err := url.Parse(src[1])
		if err != nil || fu.Scheme != "https" || fu.Host != googleFontHost {
			return "", fmt.Errorf("arquivo de fonte fora de %s: %s", googleFontHost, src[1])
		}
		data, err := b.cachedFetch(src[1], maxFontFile)
		if err != nil {
			return "", err
		}
		if len(data) < 4 || string(data[:4]) != "wOF2" {
			return "", fmt.Errorf("%s não é um arquivo woff2", src[1])
		}
		sum := sha256.Sum256(data)
		name := hex.EncodeToString(sum[:4]) + ".woff2"
		if path := "assets/fonts/" + name; !b.emitted[path] {
			b.emitted[path] = true
			b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: name, Path: "assets/fonts", Document: data})
		}

		block := reFaceSrc.ReplaceAllLiteralString(f.block, "url(/assets/fonts/"+name+")")
		block = reFaceDefaults.ReplaceAllString(block, "")
		if count[faceKey(f.block)] == 1 {
			block = reUnicodeRangeDecl.ReplaceAllString(block, "")
		}
		out.WriteString(block)
	}
	return out.String(), nil
}

var (
	reUnicodeRangeDecl = regexp.MustCompile(`\s*unicode-range\s*:[^;}]+;?`)
	reFaceFamily       = regexp.MustCompile(`font-family\s*:\s*([^;}]+)`)
	reFaceStyle        = regexp.MustCompile(`font-style\s*:\s*([^;}]+)`)
	reFaceWeight       = regexp.MustCompile(`font-weight\s*:\s*([^;}]+)`)
)

func faceKey(block string) string {
	part := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(block); m != nil {
			return strings.TrimSpace(m[1])
		}
		return ""
	}
	return part(reFaceFamily) + "|" + part(reFaceStyle) + "|" + part(reFaceWeight)
}

const maxSubsetChars = 600

var (
	reRuntimeText = regexp.MustCompile(`get\.(?:Path|Param|Dotenv)\s*\(|\bfetch\s*\(|XMLHttpRequest|WebSocket|EventSource|localStorage|sessionStorage|\blocation\b|\bDate\b|\bIntl\b|toLocale|\.value\b|\bprompt\s*\(|\.innerText|\.textContent`)
	reCSSString   = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'`)
	reCSSEscape   = regexp.MustCompile(`\\([0-9a-fA-F]{1,6})\s?`)
)

var visibleAttrs = map[string]bool{"alt": true, "placeholder": true, "value": true, "label": true}

type siteText struct {
	chars       string
	base        string
	runtimeText bool
	perFamily   map[string]string
	noItalic    map[string]bool
}

var reNonTextCall = regexp.MustCompile(`\b(?:classList\s*\.\s*(?:add|remove|toggle|contains|replace)|querySelector(?:All)?|getElementById|getElementsByClassName|getAttribute|hasAttribute|removeAttribute|addEventListener|removeEventListener|Redirect|assign|fetch|getItem|setItem|removeItem|require)\s*\([^)]*\)|\bfrom\s*["'][^"']*["']|\bimport\s*(?:\([^)]*\)|["'][^"']*["'])`)

var reSetAttr = regexp.MustCompile(`\bsetAttribute\s*\(\s*["']([\w:-]+)["']\s*,[^)]*\)`)

func textStrings(code string) string {
	code = reNonTextCall.ReplaceAllString(code, " ")
	code = reSetAttr.ReplaceAllStringFunc(code, func(m string) string {
		if visibleAttrs[strings.ToLower(reSetAttr.FindStringSubmatch(m)[1])] {
			return " " + m[strings.IndexByte(m, ',')+1:]
		}
		return " "
	})
	return stringContents(code)
}

func stringContents(code string) string {
	mask := jsMask(code)
	var b strings.Builder
	for i := 0; i < len(code); i++ {
		if !mask[i] || (i > 0 && mask[i-1]) {
			continue
		}
		if q := code[i]; q == '"' || q == '\'' || q == '`' {
			if end := skipJSString(code, i); end > i {
				b.WriteString(code[i+1 : end])
				b.WriteByte(' ')
				i = end
			}
		}
	}
	return b.String()
}

func cssContentText(css string) string {
	var b strings.Builder
	var walk func(ns []*cssNode)
	walk = func(ns []*cssNode) {
		for _, n := range ns {
			switch n.kind {
			case cssGroup:
				walk(n.kids)
			case cssRule:
				for _, d := range n.decls {
					if !strings.EqualFold(d.prop, "content") {
						continue
					}
					for _, m := range reCSSString.FindAllStringSubmatch(d.value, -1) {
						s := m[1] + m[2]
						s = reCSSEscape.ReplaceAllStringFunc(s, func(e string) string {
							var r rune
							if _, err := fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(e, `\`)), "%x", &r); err == nil {
								return string(r)
							}
							return ""
						})
						b.WriteString(s + " ")
					}
				}
			}
		}
	}
	walk(parseCSSTree(css))
	return b.String()
}

func scanSiteText(p *entities.Project) siteText {
	var text strings.Builder
	runtime := false

	paths := make([]string, 0, len(p.Files))
	for path := range p.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	text.WriteString(i18nText(p.I18n) + " ")
	seenCSS := map[string]bool{}
	for _, path := range paths {
		code := p.Files[path]
		text.WriteString(textStrings(code.Script) + " ")
		if reRuntimeText.MatchString(code.Script) {
			runtime = true
		}
		walkNodes(code.Template, func(n *entities.Node) {
			switch n.Kind {
			case entities.NodeText:
				text.WriteString(html.UnescapeString(n.Text) + " ")
			case entities.NodeInterp, entities.NodeIf, entities.NodeFor:
				text.WriteString(textStrings(n.Text) + " ")
				if reRuntimeText.MatchString(n.Text) {
					runtime = true
				}
			}
			for _, a := range n.Attrs {
				if a.Kind == entities.AttrBind {
					runtime = true
				}
				for _, part := range a.Parts {
					if part.Expr {
						text.WriteString(textStrings(part.Text) + " ")
						if reRuntimeText.MatchString(part.Text) {
							runtime = true
						}
					} else if visibleAttrs[strings.ToLower(a.Name)] || n.Kind == entities.NodeComponent {
						text.WriteString(html.UnescapeString(part.Text) + " ")
					}
				}
			}
		})
		for _, cssPath := range code.Css {
			if seenCSS[cssPath] {
				continue
			}
			seenCSS[cssPath] = true
			if data, err := os.ReadFile(cssPath); err == nil {
				text.WriteString(cssContentText(string(data)) + " ")
			}
		}
	}

	var base strings.Builder
	for _, path := range paths {
		base.WriteString(textStrings(p.Files[path].Script) + " ")
	}
	for cssPath := range seenCSS {
		if data, err := os.ReadFile(cssPath); err == nil {
			base.WriteString(cssContentText(string(data)) + " ")
		}
	}
	return siteText{chars: normalizeChars(text.String()), base: normalizeChars(base.String()), runtimeText: runtime}
}

func (b *builder) subsetOn() bool {
	if b.site == nil {
		return false
	}
	switch mode := strings.ToLower(b.p.Settings.GetPrd().GetFontSubset()); mode {
	case "", "auto":
		return !b.site.runtimeText
	case "text":
		return true
	case "latin":
		return false
	default:
		if !b.warned["fontSubset"] {
			b.warned["fontSubset"] = true
			b.warn(`prd.fontSubset %q não existe (use "auto", "text" ou "latin"); usando "auto"`, mode)
		}
		return !b.site.runtimeText
	}
}

func (b *builder) subsetText(family string) string {
	if !b.subsetOn() {
		return ""
	}
	text := b.site.chars
	if t, ok := b.site.perFamily[family]; ok {
		text = t
	}
	if n := len([]rune(text)); n > maxSubsetChars {
		return ""
	}
	return text
}

func (b *builder) fetchFontCSS(cssURL string) (string, error) {
	base, query, _ := strings.Cut(cssURL, "?")
	var fams, others []string
	for _, kv := range strings.Split(query, "&") {
		if strings.HasPrefix(kv, "family=") {
			fams = append(fams, kv)
		} else if kv != "" {
			others = append(others, kv)
		}
	}
	if !b.subsetOn() || len(fams) == 0 {
		body, err := b.cachedFetch(cssURL, maxFontCSS)
		return string(body), err
	}
	var out strings.Builder
	for _, fam := range fams {
		name := familyName(strings.TrimPrefix(fam, "family="))
		u := base + "?" + strings.Join(append([]string{fam}, others...), "&")
		if !strings.Contains(fam, "|") {
			u = withText(u, b.subsetText(name))
		} else {
			u = withText(u, b.subsetText(""))
		}
		body, err := b.cachedFetch(u, maxFontCSS)
		if err != nil {
			return "", err
		}
		out.Write(body)
		out.WriteByte('\n')
	}
	return out.String(), nil
}

func googleFamilies(p *entities.Project) map[string]bool {
	out := map[string]bool{}
	seen := map[string]bool{}
	for _, f := range p.Files {
		for _, cssPath := range f.Css {
			if seen[cssPath] {
				continue
			}
			seen[cssPath] = true
			if data, err := os.ReadFile(cssPath); err == nil {
				for _, m := range reGoogleImport.FindAllStringSubmatch(string(data), -1) {
					for _, n := range familiesOf(m[1]) {
						out[n] = true
					}
				}
			}
		}
	}
	return out
}

func withText(cssURL, text string) string {
	if text == "" || strings.Contains(cssURL, "&text=") || strings.Contains(cssURL, "?text=") {
		return cssURL
	}
	enc := strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
	return cssURL + "&text=" + enc
}

type simpleSubject struct {
	tag     string
	classes []string
	id      string
}

func subjectOf(sel string) (simpleSubject, bool) {

	depth, last := 0, 0
	for i := 0; i < len(sel); i++ {
		switch sel[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ' ', '>', '+', '~', '\t', '\n':
			if depth == 0 {
				last = i + 1
			}
		}
	}
	comp := strings.TrimSpace(sel[last:])
	var s simpleSubject
	for i := 0; i < len(comp); {
		switch c := comp[i]; {
		case c == '.' || c == '#':
			j := i + 1
			for j < len(comp) && isCSSNameChar(comp[j]) {
				j++
			}
			if c == '.' {
				s.classes = append(s.classes, comp[i+1:j])
			} else {
				s.id = comp[i+1 : j]
			}
			i = j
		case c == '[' || c == '(':
			open, close := c, byte(']')
			if c == '(' {
				close = ')'
			}
			d := 0
			for ; i < len(comp); i++ {
				if comp[i] == open {
					d++
				} else if comp[i] == close {
					if d--; d == 0 {
						i++
						break
					}
				}
			}
		case c == ':':
			i++
			for i < len(comp) && comp[i] == ':' {
				i++
			}
			for i < len(comp) && isCSSNameChar(comp[i]) {
				i++
			}
		case c == '*':
			return simpleSubject{}, false
		case isCSSNameStart(c) && i == 0:
			j := i
			for j < len(comp) && isCSSNameChar(comp[j]) {
				j++
			}
			s.tag = strings.ToLower(comp[i:j])
			i = j
		default:
			return simpleSubject{}, false
		}
	}
	if s.tag == "" && len(s.classes) == 0 && s.id == "" {
		return simpleSubject{}, false
	}
	if s.tag == "html" || s.tag == "body" {
		return simpleSubject{}, false
	}
	return s, true
}

func (s simpleSubject) matches(n *entities.Node) bool {
	if n.Kind != entities.NodeElement || (s.tag != "" && s.tag != strings.ToLower(n.Tag)) {
		return false
	}
	if len(s.classes) == 0 && s.id == "" {
		return true
	}
	have := map[string]bool{}
	haveID := ""
	dynamic := false
	for _, a := range n.Attrs {
		switch strings.ToLower(a.Name) {
		case "class":
			if a.Kind != entities.AttrStatic {
				dynamic = true
			}
			for _, c := range strings.Fields(a.Literal()) {
				have[c] = true
			}
		case "id":
			if a.Kind != entities.AttrStatic {
				dynamic = true
			}
			haveID = a.Literal()
		}
	}
	if dynamic {
		return true
	}
	for _, c := range s.classes {
		if !have[c] {
			return false
		}
	}
	return s.id == "" || s.id == haveID
}

func subtreeText(nodes []*entities.Node, b *strings.Builder) {
	for _, n := range nodes {
		switch n.Kind {
		case entities.NodeText:
			b.WriteString(html.UnescapeString(n.Text) + " ")
		case entities.NodeInterp, entities.NodeIf, entities.NodeFor:
			b.WriteString(textStrings(n.Text) + " ")
		}
		for _, a := range n.Attrs {
			for _, part := range a.Parts {
				if part.Expr {
					b.WriteString(textStrings(part.Text) + " ")
				} else if visibleAttrs[strings.ToLower(a.Name)] {
					b.WriteString(html.UnescapeString(part.Text) + " ")
				}
			}
		}
		subtreeText(n.Children, b)
		subtreeText(n.Else, b)
	}
}

type fontRule struct {
	subjects []simpleSubject
	unsafe   bool
}

func famText(p *entities.Project, trees []pageTree, base string, families map[string]bool) (map[string]string, map[string]bool) {

	rulesByCSS := map[string]map[string]*fontRule{}
	italicByCSS := map[string][]simpleSubject{}
	italicAll := false
	unsafe := map[string]bool{}
	var cur map[string]*fontRule
	get := func(f string) *fontRule {
		if cur[f] == nil {
			cur[f] = &fontRule{}
		}
		return cur[f]
	}

	jsClasses, jsIDs := false, false
	for _, f := range p.Files {
		if reClassAPI.MatchString(f.Script) || reNpmJS.MatchString(f.Script) {
			jsClasses = true
		}
		if reIDAPI.MatchString(f.Script) || reNpmJS.MatchString(f.Script) {
			jsIDs = true
		}
	}

	seen := map[string]bool{}
	for _, f := range p.Files {
		for _, cssPath := range f.Css {
			if seen[cssPath] {
				continue
			}
			seen[cssPath] = true
			data, err := os.ReadFile(cssPath)
			if err != nil {
				continue
			}
			cur = map[string]*fontRule{}
			rulesByCSS[cssPath] = cur
			curPath := cssPath
			var walk func(ns []*cssNode)
			walk = func(ns []*cssNode) {
				for _, n := range ns {
					switch n.kind {
					case cssGroup:
						walk(n.kids)
					case cssRule:
						for _, d := range n.decls {
							low := strings.ToLower(d.value)
							if (strings.EqualFold(d.prop, "font-style") || strings.EqualFold(d.prop, "font")) && (strings.Contains(low, "italic") || strings.Contains(low, "oblique")) {
								for _, sel := range splitSelectors(n.prelude) {
									if sub, ok := subjectOf(sel); ok {
										italicByCSS[curPath] = append(italicByCSS[curPath], sub)
									} else {
										italicAll = true
									}
								}
							}
							switch {
							case strings.EqualFold(d.prop, "font-family"):
								for _, name := range strings.Split(low, ",") {
									name = strings.Trim(strings.TrimSpace(name), `"'`)
									if !families[name] {
										continue
									}
									fr := get(name)
									for _, sel := range splitSelectors(n.prelude) {
										sub, ok := subjectOf(sel)
										if !ok || (len(sub.classes) > 0 && jsClasses) || (sub.id != "" && jsIDs) {
											unsafe[name] = true
											continue
										}
										fr.subjects = append(fr.subjects, sub)
									}
								}
							default:

								for fam := range families {
									if strings.Contains(low, fam) {
										unsafe[fam] = true
									}
								}
							}
						}
					case cssRaw:
						low := strings.ToLower(n.raw)
						if (strings.Contains(low, "italic") || strings.Contains(low, "oblique")) && !strings.HasPrefix(strings.TrimSpace(low), "@font-face") {
							italicAll = true
						}
						if !strings.HasPrefix(strings.TrimSpace(low), "@font-face") && !strings.HasPrefix(strings.TrimSpace(low), "@import") {
							for fam := range families {
								if strings.Contains(low, fam) {
									unsafe[fam] = true
								}
							}
						}
					}
				}
			}
			walk(parseCSSTree(string(data)))
		}
	}

	for _, pt := range trees {
		walkNodes(pt.tree, func(n *entities.Node) {
			for _, a := range n.Attrs {
				for _, part := range a.Parts {
					low := strings.ToLower(part.Text)
					for fam := range families {
						if (strings.EqualFold(a.Name, "font-family") || strings.EqualFold(a.Name, "style") || part.Expr) && strings.Contains(low, fam) {
							unsafe[fam] = true
						}
					}
				}
			}
		})
	}

	text := map[string]*strings.Builder{}
	for fam := range families {
		if !unsafe[fam] {
			text[fam] = &strings.Builder{}
			text[fam].WriteString(base)
		}
	}
	used := map[string]bool{}
	for _, pt := range trees {
		for cssPath := range pt.css {
			for fam, fr := range rulesByCSS[cssPath] {
				b := text[fam]
				if b == nil || len(fr.subjects) == 0 {
					continue
				}
				used[fam] = true
				walkNodes(pt.tree, func(n *entities.Node) {
					for _, sub := range fr.subjects {
						if sub.matches(n) {
							subtreeText(n.Children, b)
							subtreeText(n.Else, b)
							return
						}
					}
				})
			}
		}
	}
	out := map[string]string{}
	for fam, b := range text {
		if used[fam] {
			out[fam] = normalizeChars(b.String())
		}
	}

	jsItalic := italicAll
	for _, file := range p.Files {
		if reItalicJS.MatchString(file.Script) {
			jsItalic = true
		}
	}
	noItalic := map[string]bool{}
	if !jsItalic {
		for fam := range out {
			needed := false
			for _, pt := range trees {
				var italics []simpleSubject
				for cssPath := range pt.css {
					italics = append(italics, italicByCSS[cssPath]...)
				}
				for cssPath := range pt.css {
					fr := rulesByCSS[cssPath][fam]
					if fr == nil {
						continue
					}
					if italicNeededIn(pt.tree, fr.subjects, italics) {
						needed = true
					}
				}
			}
			if !needed {
				noItalic[fam] = true
			}
		}
	}
	return out, noItalic
}

var reItalicJS = regexp.MustCompile(`(?i)italic|oblique|fontStyle`)

var italicTags = map[string]bool{"em": true, "i": true, "cite": true, "dfn": true, "var": true, "address": true}

func italicNeededIn(tree []*entities.Node, fontSubjects, italics []simpleSubject) bool {
	isItalic := func(n *entities.Node) bool {
		if n.Kind != entities.NodeElement {
			return false
		}
		if italicTags[strings.ToLower(n.Tag)] {
			return true
		}
		for _, a := range n.Attrs {
			if strings.EqualFold(a.Name, "style") && reItalicJS.MatchString(a.Literal()+a.Expr) {
				return true
			}
		}
		for _, s := range italics {
			if s.matches(n) {
				return true
			}
		}
		return false
	}
	anyItalic := func(nodes []*entities.Node) bool {
		found := false
		walkNodes(nodes, func(n *entities.Node) { found = found || isItalic(n) })
		return found
	}
	var visit func(nodes []*entities.Node, ancestors []*entities.Node) bool
	visit = func(nodes []*entities.Node, ancestors []*entities.Node) bool {
		for _, n := range nodes {
			for _, sub := range fontSubjects {
				if sub.matches(n) {
					for _, a := range ancestors {
						if isItalic(a) {
							return true
						}
					}
					if isItalic(n) || anyItalic(n.Children) || anyItalic(n.Else) {
						return true
					}
					break
				}
			}
			next := append(append([]*entities.Node{}, ancestors...), n)
			if visit(n.Children, next) || visit(n.Else, next) {
				return true
			}
		}
		return false
	}
	return visit(tree, nil)
}

func normalizeChars(s string) string {
	set := map[rune]bool{' ': true}
	for r := '0'; r <= '9'; r++ {
		set[r] = true
	}
	for _, r := range s {
		if r >= ' ' && r != 0x7f && r != 0xfeff && r != 0xfffd && !(r >= 0x80 && r < 0xa0) {
			set[r] = true
		}
	}
	runes := make([]rune, 0, len(set))
	for r := range set {
		runes = append(runes, r)
	}
	sort.Slice(runes, func(i, j int) bool { return runes[i] < runes[j] })
	return string(runes)
}

type pageTree struct {
	tree []*entities.Node
	css  map[string]bool
}

func (b *builder) expandedTrees(layout *entities.CodeInput) []pageTree {
	var out []pageTree
	for _, pg := range b.p.Pages {
		page := b.p.Files[pg.File]
		if page == nil {
			continue
		}
		pc := &pageCtx{b: b, layout: layout, page: page, lang: pg.Lang, seen: map[string]bool{}, meta: map[string]string{}}
		pc.register(layout, false)
		tree := pc.expand(layout, layout.Template, nil)
		css := map[string]bool{}
		for _, c := range pc.css {
			css[c] = true
		}
		out = append(out, pageTree{tree: tree, css: css})
	}
	return out
}

var (
	reFaceDefaults = regexp.MustCompile(`\s*font-(?:style\s*:\s*normal|weight\s*:\s*400)\s*;`)
	reFaceItalic   = regexp.MustCompile(`font-style\s*:\s*(?:italic|oblique)`)
)

func (b *builder) skipItalic(block string) bool {
	if b.site == nil || !b.subsetOn() || !reFaceItalic.MatchString(block) {
		return false
	}
	m := reFaceFamily.FindStringSubmatch(block)
	if m == nil {
		return false
	}
	name := strings.ToLower(strings.Trim(strings.TrimSpace(m[1]), `"'`))
	return b.site.noItalic[name]
}
