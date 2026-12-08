package compiler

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

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
)

const fontUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

const (
	schemeHTTPS    = "https"
	googleCSSHost  = "fonts.googleapis.com"
	googleFontHost = "fonts.gstatic.com"
	maxFontCSS     = 512 << 10
	maxFontFile    = 2 << 20
)

var fontFetch = httpFontFetch

func allowedFontHost(u *url.URL) bool {
	return u.Scheme == schemeHTTPS && (u.Host == googleCSSHost || u.Host == googleFontHost)
}

// httpFontFetch downloads from Google Fonts only: CSS from fonts.googleapis.com
// and font files from fonts.gstatic.com, over https, following at most three
// redirects that stay on those hosts. It sends a desktop Chrome User-Agent
// because Google picks the font format from it, and only a modern browser gets
// woff2 split into unicode-range subsets. Responses larger than maxBytes and
// any status other than 200 are errors.
func httpFontFetch(rawURL string, maxBytes int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || !allowedFontHost(u) {
		return nil, errors.URLNotAllowed(rawURL, "https://"+googleCSSHost+" and https://"+googleFontHost)
	}
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || !allowedFontHost(req.URL) {
				return errors.RedirectNotAllowed(req.URL.Host)
			}
			return nil
		},
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fontUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.HTTPStatus(rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.ResponseTooLarge(rawURL, maxBytes)
	}
	return data, nil
}

// cachedFetch serves a URL from PIERROT_HOME/cache/fonts, where the file name
// is the sha256 of the URL, and downloads it only when it is not there yet.
// After the first build a project builds without network access. Cached
// responses never expire, so a new version of a font published by Google
// only reaches the site after `pierrot cache clean`. Failing to write to the
// cache is not an error: the file is simply downloaded again next time.
func cachedFetch(rawURL string, maxBytes int64) ([]byte, error) {
	sum := sha256.Sum256([]byte(rawURL))
	dir, dirErr := home.FontCacheDir()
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

		_ = os.WriteFile(path, data, 0o644)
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

// selfHostFonts replaces each Google Fonts @import in css with @font-face
// blocks that point to woff2 files written to assets/fonts, so the page loads
// no third-party CSS or fonts and the CSP can stay on 'self'. The non-ASCII
// characters of knownText decide which of Google's subsets (latin-ext,
// cyrillic...) are kept, and latin is always kept. When a family is left with
// a single face, its unicode-range is dropped, since that file is used for
// every character anyway. If the fonts of an @import cannot be hosted, for
// example with no network and nothing cached, the @import stays and a warning
// says the fonts will come from Google.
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
			b.warn(errors.FontHostingFailed(m[1], err))
			return stmt
		}
		return out
	})
}

func (b *builder) hostOne(cssURL string, known map[rune]bool) (string, error) {
	u, err := url.Parse(cssURL)
	if err != nil || u.Scheme != schemeHTTPS || u.Host != googleCSSHost {
		return "", errors.URLNotAllowed(cssURL, "https://"+googleCSSHost)
	}
	body, err := b.fetchFontCSS(cssURL)
	if err != nil {
		return "", err
	}
	faces := parseFontFaces(body)
	if len(faces) == 0 {
		return "", errors.NoFontFaces(cssURL)
	}
	chosen := b.chooseFaces(faces, known)

	count := map[string]int{}
	for _, f := range chosen {
		count[faceKey(f.block)]++
	}

	var out strings.Builder
	for _, f := range chosen {
		block, err := b.hostFace(f.block)
		if err != nil {
			return "", err
		}
		if count[faceKey(f.block)] == 1 {
			block = reUnicodeRangeDecl.ReplaceAllString(block, "")
		}
		out.WriteString(block)
	}
	return out.String(), nil
}

func (b *builder) chooseFaces(faces []fontFace, known map[rune]bool) []fontFace {
	var chosen []fontFace
	for _, f := range faces {
		if f.wanted(known) && !b.skipItalic(f.block) {
			chosen = append(chosen, f)
		}
	}
	if len(chosen) == 0 {
		return faces
	}
	return chosen
}

func (b *builder) hostFace(block string) (string, error) {
	src := reFaceSrc.FindStringSubmatch(block)
	if src == nil {
		return "", errors.FontFaceNoURL()
	}
	fu, err := url.Parse(src[1])
	if err != nil || fu.Scheme != schemeHTTPS || fu.Host != googleFontHost {
		return "", errors.FontOutsideHost(src[1], googleFontHost)
	}
	data, err := cachedFetch(src[1], maxFontFile)
	if err != nil {
		return "", err
	}
	if len(data) < 4 || string(data[:4]) != "wOF2" {
		return "", errors.NotWoff2(src[1])
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:4]) + ".woff2"
	if path := "assets/fonts/" + name; !b.emitted[path] {
		b.emitted[path] = true
		b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: name, Path: "assets/fonts", Document: data})
	}
	block = reFaceSrc.ReplaceAllLiteralString(block, "url(/assets/fonts/"+name+")")
	return reFaceDefaults.ReplaceAllString(block, ""), nil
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

// siteText is what the build knows about the text the site can show. chars
// has every character found in templates, scripts, CSS content and
// translations; base has only what applies to any font (script strings and
// CSS content), the starting point of per-family subsets. runtimeText is set
// when some text only exists at runtime (fetch, location, dates, user input),
// which turns "auto" subsetting off because the characters cannot be known.
// perFamily and noItalic come from famText.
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
	walkCSS(parseCSSTree(css), func(n *cssNode) {
		if n.kind != cssRule {
			return
		}
		for _, d := range n.decls {
			if strings.EqualFold(d.prop, "content") {
				writeCSSStrings(&b, d.value)
			}
		}
	})
	return b.String()
}

func writeCSSStrings(b *strings.Builder, value string) {
	for _, m := range reCSSString.FindAllStringSubmatch(value, -1) {
		b.WriteString(reCSSEscape.ReplaceAllStringFunc(m[1]+m[2], unescapeCSS) + " ")
	}
}

func unescapeCSS(e string) string {
	var r rune
	if _, err := fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(e, `\`)), "%x", &r); err == nil {
		return string(r)
	}
	return ""
}

func walkCSS(ns []*cssNode, fn func(*cssNode)) {
	for _, n := range ns {
		if n.kind == cssGroup {
			walkCSS(n.kids, fn)
			continue
		}
		fn(n)
	}
}

func eachCSS(p *entities.Project, fn func(path, data string)) {
	seen := map[string]bool{}
	for _, f := range p.Files {
		for _, cssPath := range f.CSS {
			if seen[cssPath] {
				continue
			}
			seen[cssPath] = true
			if data, err := readCSS(cssPath); err == nil {
				fn(cssPath, data)
			}
		}
	}
}

func scanSiteText(p *entities.Project) siteText {
	paths := sortedFiles(p)
	ts := &textScan{}
	ts.text.WriteString(i18nText(p.I18n) + " ")
	seenCSS := map[string]bool{}
	for _, path := range paths {
		code := p.Files[path]
		ts.code(code.Script)
		walkNodes(code.Template, ts.node)
		for _, cssPath := range code.CSS {
			if seenCSS[cssPath] {
				continue
			}
			seenCSS[cssPath] = true
			if data, err := readCSS(cssPath); err == nil {
				ts.text.WriteString(cssContentText(data) + " ")
			}
		}
	}
	return siteText{chars: normalizeChars(ts.text.String()), base: baseText(p, paths, seenCSS), runtimeText: ts.runtime}
}

type textScan struct {
	text    strings.Builder
	runtime bool
}

func (t *textScan) code(js string) {
	t.text.WriteString(textStrings(js) + " ")
	if reRuntimeText.MatchString(js) {
		t.runtime = true
	}
}

func (t *textScan) node(n *entities.Node) {
	switch n.Kind {
	case entities.NodeText:
		t.text.WriteString(html.UnescapeString(n.Text) + " ")
	case entities.NodeInterp, entities.NodeIf, entities.NodeFor:
		t.code(n.Text)
	}
	for _, a := range n.Attrs {
		t.attr(n, a)
	}
}

func (t *textScan) attr(n *entities.Node, a entities.Attr) {
	if a.Kind == entities.AttrBind {
		t.runtime = true
	}
	visible := visibleAttrs[strings.ToLower(a.Name)] || n.Kind == entities.NodeComponent
	for _, part := range a.Parts {
		if part.Expr {
			t.code(part.Text)
		} else if visible {
			t.text.WriteString(html.UnescapeString(part.Text) + " ")
		}
	}
}

func baseText(p *entities.Project, paths []string, css map[string]bool) string {
	var base strings.Builder
	for _, path := range paths {
		base.WriteString(textStrings(p.Files[path].Script) + " ")
	}
	for cssPath := range css {
		if data, err := os.ReadFile(cssPath); err == nil {
			base.WriteString(cssContentText(string(data)) + " ")
		}
	}
	return normalizeChars(base.String())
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
			b.warn(errors.UnknownFontSubset(mode))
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

// fetchFontCSS downloads the CSS of a Google Fonts URL. Without subsetting it
// is one request for the URL as written. With subsetting every family is
// requested on its own with &text= set to the characters it draws, because a
// single text= on a URL with several families would give each of them the
// text of all the others. A family written with the old "|" syntax cannot be
// split and gets the text of the whole site.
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
		body, err := cachedFetch(cssURL, maxFontCSS)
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
		body, err := cachedFetch(u, maxFontCSS)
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
	eachCSS(p, func(_, data string) {
		for _, m := range reGoogleImport.FindAllStringSubmatch(data, -1) {
			for _, n := range familiesOf(m[1]) {
				out[n] = true
			}
		}
	})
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
	s, ok := parseCompound(lastCompound(sel))
	if !ok || (s.tag == "" && len(s.classes) == 0 && s.id == "") || s.tag == "html" || s.tag == "body" {
		return simpleSubject{}, false
	}
	return s, true
}

func lastCompound(sel string) string {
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
	return strings.TrimSpace(sel[last:])
}

func parseCompound(comp string) (simpleSubject, bool) {
	var s simpleSubject
	for i := 0; i < len(comp); {
		c := comp[i]
		switch {
		case c == '.':
			j := nameEnd(comp, i+1)
			s.classes = append(s.classes, comp[i+1:j])
			i = j
		case c == '#':
			j := nameEnd(comp, i+1)
			s.id = comp[i+1 : j]
			i = j
		case c == '[' || c == '(':
			i = skipGroup(comp, i)
		case c == ':':
			i = skipPseudo(comp, i)
		case isCSSNameStart(c) && i == 0:
			j := nameEnd(comp, i)
			s.tag = strings.ToLower(comp[i:j])
			i = j
		default:
			return simpleSubject{}, false
		}
	}
	return s, true
}

func nameEnd(s string, i int) int {
	for i < len(s) && isCSSNameChar(s[i]) {
		i++
	}
	return i
}

func skipGroup(s string, i int) int {
	open, closing := s[i], byte(']')
	if open == '(' {
		closing = ')'
	}
	depth := 0
	for ; i < len(s); i++ {
		switch s[i] {
		case open:
			depth++
		case closing:
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return i
}

func skipPseudo(s string, i int) int {
	i++
	for i < len(s) && s[i] == ':' {
		i++
	}
	return nameEnd(s, i)
}

func (s simpleSubject) matches(n *entities.Node) bool {
	if n.Kind != entities.NodeElement || (s.tag != "" && s.tag != strings.ToLower(n.Tag)) {
		return false
	}
	if len(s.classes) == 0 && s.id == "" {
		return true
	}
	have, haveID, dynamic := classAndID(n)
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

func classAndID(n *entities.Node) (map[string]bool, string, bool) {
	classes := map[string]bool{}
	id, dynamic := "", false
	for _, a := range n.Attrs {
		name := strings.ToLower(a.Name)
		if name != attrClass && name != "id" {
			continue
		}
		dynamic = dynamic || a.Kind != entities.AttrStatic
		if name == "id" {
			id = a.Literal()
			continue
		}
		for _, c := range strings.Fields(a.Literal()) {
			classes[c] = true
		}
	}
	return classes, id, dynamic
}

func matchesAny(subjects []simpleSubject, n *entities.Node) bool {
	for _, s := range subjects {
		if s.matches(n) {
			return true
		}
	}
	return false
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
}

// famText works out, for each Google font family, which text it really draws
// and whether it is ever shown in italics. It reads every CSS rule that sets
// font-family to one of the families and matches its selector against the
// page templates with components expanded, collecting the text inside the
// matching elements on top of base. A family is unsafe, and gets the text of
// the whole site, when a selector cannot be matched statically, when scripts
// change the classes or ids it relies on, or when it shows up in a style
// attribute or an expression. A family that no italic rule can reach goes to
// noItalic, so its italic faces are not downloaded; any mention of italics in
// the scripts turns that off for every family.
func famText(p *entities.Project, trees []pageTree, base string, families map[string]bool) (map[string]string, map[string]bool) {
	s := newFamScan(p, families)
	eachCSS(p, s.scanCSS)
	s.scanTemplates(trees)
	out := s.textPerFamily(trees, base)
	if s.italicAll || anyScript(p, reItalicJS) {
		return out, map[string]bool{}
	}
	return out, s.noItalic(out, trees)
}

type famScan struct {
	families    map[string]bool
	jsClasses   bool
	jsIDs       bool
	rulesByCSS  map[string]map[string]*fontRule
	italicByCSS map[string][]simpleSubject
	italicAll   bool
	unsafe      map[string]bool
}

func newFamScan(p *entities.Project, families map[string]bool) *famScan {
	s := &famScan{
		families:    families,
		rulesByCSS:  map[string]map[string]*fontRule{},
		italicByCSS: map[string][]simpleSubject{},
		unsafe:      map[string]bool{},
	}
	for _, f := range p.Files {
		npm := reNpmJS.MatchString(f.Script)
		s.jsClasses = s.jsClasses || npm || reClassAPI.MatchString(f.Script)
		s.jsIDs = s.jsIDs || npm || reIDAPI.MatchString(f.Script)
	}
	return s
}

func (s *famScan) scanCSS(path, data string) {
	rules := map[string]*fontRule{}
	s.rulesByCSS[path] = rules
	walkCSS(parseCSSTree(data), func(n *cssNode) {
		if n.kind == cssRaw {
			s.raw(n.raw)
			return
		}
		for _, d := range n.decls {
			s.decl(path, rules, n.prelude, d)
		}
	})
}

func (s *famScan) decl(path string, rules map[string]*fontRule, prelude string, d cssDecl) {
	low := strings.ToLower(d.value)
	if (strings.EqualFold(d.prop, "font-style") || strings.EqualFold(d.prop, "font")) && hasItalicWord(low) {
		s.addItalic(path, prelude)
	}
	if !strings.EqualFold(d.prop, "font-family") {
		s.markMentioned(low)
		return
	}
	for _, name := range strings.Split(low, ",") {
		name = strings.Trim(strings.TrimSpace(name), `"'`)
		if s.families[name] {
			s.addFontRule(rules, name, prelude)
		}
	}
}

func (s *famScan) raw(raw string) {
	low := strings.ToLower(raw)
	head := strings.TrimSpace(low)
	if strings.HasPrefix(head, "@font-face") {
		return
	}
	if hasItalicWord(low) {
		s.italicAll = true
	}
	if !strings.HasPrefix(head, "@import") {
		s.markMentioned(low)
	}
}

func hasItalicWord(low string) bool {
	return strings.Contains(low, "italic") || strings.Contains(low, "oblique")
}

func (s *famScan) addItalic(path, prelude string) {
	for _, sel := range splitSelectors(prelude) {
		if sub, ok := subjectOf(sel); ok {
			s.italicByCSS[path] = append(s.italicByCSS[path], sub)
		} else {
			s.italicAll = true
		}
	}
}

func (s *famScan) addFontRule(rules map[string]*fontRule, name, prelude string) {
	fr := rules[name]
	if fr == nil {
		fr = &fontRule{}
		rules[name] = fr
	}
	for _, sel := range splitSelectors(prelude) {
		sub, ok := subjectOf(sel)
		if !ok || (len(sub.classes) > 0 && s.jsClasses) || (sub.id != "" && s.jsIDs) {
			s.unsafe[name] = true
			continue
		}
		fr.subjects = append(fr.subjects, sub)
	}
}

func (s *famScan) markMentioned(low string) {
	for fam := range s.families {
		if strings.Contains(low, fam) {
			s.unsafe[fam] = true
		}
	}
}

func (s *famScan) scanTemplates(trees []pageTree) {
	for _, pt := range trees {
		walkNodes(pt.tree, func(n *entities.Node) {
			for _, a := range n.Attrs {
				fontAttr := strings.EqualFold(a.Name, "font-family") || strings.EqualFold(a.Name, attrStyle)
				for _, part := range a.Parts {
					if fontAttr || part.Expr {
						s.markMentioned(strings.ToLower(part.Text))
					}
				}
			}
		})
	}
}

func (s *famScan) textPerFamily(trees []pageTree, base string) map[string]string {
	text := s.textBuilders(base)
	used := map[string]bool{}
	for _, pt := range trees {
		for cssPath := range pt.css {
			for fam, fr := range s.rulesByCSS[cssPath] {
				if b := text[fam]; b != nil && len(fr.subjects) > 0 {
					used[fam] = true
					subjectText(pt.tree, fr.subjects, b)
				}
			}
		}
	}
	out := map[string]string{}
	for fam, b := range text {
		if used[fam] {
			out[fam] = normalizeChars(b.String())
		}
	}
	return out
}

func (s *famScan) textBuilders(base string) map[string]*strings.Builder {
	text := map[string]*strings.Builder{}
	for fam := range s.families {
		if !s.unsafe[fam] {
			text[fam] = &strings.Builder{}
			text[fam].WriteString(base)
		}
	}
	return text
}

func subjectText(tree []*entities.Node, subjects []simpleSubject, b *strings.Builder) {
	walkNodes(tree, func(n *entities.Node) {
		if matchesAny(subjects, n) {
			subtreeText(n.Children, b)
			subtreeText(n.Else, b)
		}
	})
}

func (s *famScan) noItalic(out map[string]string, trees []pageTree) map[string]bool {
	noItalic := map[string]bool{}
	for fam := range out {
		if !s.italicNeeded(fam, trees) {
			noItalic[fam] = true
		}
	}
	return noItalic
}

func (s *famScan) italicNeeded(fam string, trees []pageTree) bool {
	for _, pt := range trees {
		var italics []simpleSubject
		for cssPath := range pt.css {
			italics = append(italics, s.italicByCSS[cssPath]...)
		}
		for cssPath := range pt.css {
			if fr := s.rulesByCSS[cssPath][fam]; fr != nil && italicNeededIn(pt.tree, fr.subjects, italics) {
				return true
			}
		}
	}
	return false
}

func anyScript(p *entities.Project, re *regexp.Regexp) bool {
	for _, f := range p.Files {
		if re.MatchString(f.Script) {
			return true
		}
	}
	return false
}

var reItalicJS = regexp.MustCompile(`(?i)italic|oblique|fontStyle`)

var italicTags = map[string]bool{"em": true, "i": true, "cite": true, "dfn": true, "var": true, "address": true}

func italicNeededIn(tree []*entities.Node, fontSubjects, italics []simpleSubject) bool {
	c := italicCheck{fontSubjects: fontSubjects, italics: italics}
	return c.visit(tree, nil)
}

type italicCheck struct {
	fontSubjects []simpleSubject
	italics      []simpleSubject
}

func (c italicCheck) visit(nodes, ancestors []*entities.Node) bool {
	for _, n := range nodes {
		if matchesAny(c.fontSubjects, n) && c.italicAround(n, ancestors) {
			return true
		}
		next := append(append([]*entities.Node{}, ancestors...), n)
		if c.visit(n.Children, next) || c.visit(n.Else, next) {
			return true
		}
	}
	return false
}

func (c italicCheck) italicAround(n *entities.Node, ancestors []*entities.Node) bool {
	for _, a := range ancestors {
		if c.isItalic(a) {
			return true
		}
	}
	return c.isItalic(n) || c.anyItalic(n.Children) || c.anyItalic(n.Else)
}

func (c italicCheck) isItalic(n *entities.Node) bool {
	if n.Kind != entities.NodeElement {
		return false
	}
	if italicTags[strings.ToLower(n.Tag)] {
		return true
	}
	for _, a := range n.Attrs {
		if strings.EqualFold(a.Name, attrStyle) && reItalicJS.MatchString(a.Literal()+a.Expr) {
			return true
		}
	}
	return matchesAny(c.italics, n)
}

func (c italicCheck) anyItalic(nodes []*entities.Node) bool {
	found := false
	walkNodes(nodes, func(n *entities.Node) { found = found || c.isItalic(n) })
	return found
}

func normalizeChars(s string) string {
	set := map[rune]bool{' ': true}
	for r := '0'; r <= '9'; r++ {
		set[r] = true
	}
	for _, r := range s {
		if r >= ' ' && r != 0x7f && r != 0xfeff && r != 0xfffd && (r < 0x80 || r >= 0xa0) {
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
