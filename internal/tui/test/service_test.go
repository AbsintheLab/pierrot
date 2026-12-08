package test

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func requireBrowser(t *testing.T) {
	t.Helper()
	if _, err := findBrowser(""); err != nil {
		t.Skip("no Chromium browser in this environment")
	}
}

func runTests(t *testing.T, root string, settings *entities.Settings, opts entities.TestOptions) (*entities.TestSummary, string, error) {
	t.Helper()
	var out bytes.Buffer
	if opts.Wait == 0 {
		opts.Wait = 600
	}
	if opts.Timeout == 0 {
		opts.Timeout = 20000
	}
	opts.Seed = 7
	sum, err := run(context.Background(), &out, root, settings, opts)
	return sum, out.String(), err
}

const siteLayout = `<script>
    import { Home } from "./pages/home/index.pierrot";
    import { Login } from "./pages/login/index.pierrot";
    set.Default(Home);
</script>
<Page />`

func TestRunPierrotPageAndFunctions(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"src/main.pierrot":             siteLayout,
		"src/pages/home/index.pierrot": `<h1>Welcome</h1>`,
		"src/pages/login/index.pierrot": `<script>
    let userName = "";
    function signIn() { client.Redirect("/"); }
</script>
<input class="field" @bind={userName}>
<button class="signIn" @click={signIn}>Sign in</button>
<p id="echo">${userName}</p>`,
		"src/pages/login/util.ts": `export const twice = (n: number) => n * 2;`,
		"src/pages/login/index_test.pierrot": `<script>
import { twice } from "./util.ts";
var code:regex = "/^[A-Z]{3}-\d{4}$/"

function Types(page) {
    writte("ana").OnClass("field");
    expect().toHaveText("ana").onId("echo");
    click().OnClass("signIn");
    expect().toBeOnUrl("/");
    expect().toHaveText("Welcome").onTag("h1");
}
function Fails(page) {
    expect().toHaveText("something else").onId("echo");
}
function Functions() {
    expect(twice(2)).toBe(4);
    for (let i = 0; i < 20; i++) expect(code.Validate(code.Gen())).toBeTrue();
    expect(code.Validate("abc")).toBeFalse();
}
function BrokenFunction() {
    expect(twice(2)).toBe(5);
}
</script>
`,
	})
	settings := &entities.Settings{}
	settings.Dev.Entry = "./src/main.pierrot"

	sum, out, err := runTests(t, root, settings, entities.TestOptions{Paths: []string{filepath.Join(root, "src")}})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Passed != 2 || sum.Failed != 2 || sum.Ok() {
		t.Fatalf("passed %d, failed %d\n%s", sum.Passed, sum.Failed, out)
	}
	for _, want := range []string{"✓ Types", "✓ Functions", "✗ Fails", "✗ BrokenFunction", `expected "something else"`, "expected 4 to be 5", "src/pages/login/index_test.pierrot"} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
}

func TestRunFilterAndEndpointAlias(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	t.Setenv("PIERROT_TEST_ENDPOINT", "http://meu-site.exemplo:8080")
	write(t, root, map[string]string{
		"card.html":    `<h1 id="t">Hello</h1><a id="l" href="/another.html">go</a>`,
		"another.html": `<p>another</p>`,
		"card_test.pierrot": `<script>
var base:string = get.Env("PIERROT_TEST_ENDPOINT")
function Alias(card) {
    click().OnId("l");
    expect().toBeOnUrl(base + "/another.html");
}
function Ignored() { expect(1).toBe(2) }
</script>
`,
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Filter: "^Alias$"})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Passed != 1 || sum.Failed != 0 || !sum.Ok() || strings.Contains(out, "Skipped") {
		t.Fatalf("passed %d, failed %d\n%s", sum.Passed, sum.Failed, out)
	}

	sum, out, err = runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Filter: "nomatch"})
	if err != nil || sum.Ok() || !strings.Contains(sum.Aborted, "no test") {
		t.Fatalf("an empty filter should fail: %+v %v\n%s", sum, err, out)
	}
}

func TestRunResizeTriggersMediaQueriesAndResetsBetweenTests(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"resp.html": `<style>
#menu { display: block }
@media (max-width: 600px) { #menu { display: none } }
</style><nav id="menu">menu</nav><p id="w"></p>
<script>w.textContent = innerWidth + "x" + innerHeight; addEventListener("resize", () => { w.textContent = innerWidth + "x" + innerHeight })</script>`,
		"resp_test.pierrot": `<script>
function Narrow(page) {
    expect().toBeVisible().onId("menu");
    page.Resize(500);
    expect().toBeHidden().onId("menu");
}
function WithHeight(page) {
    page.Resize(900, 400);
    expect().toHaveText("900x400").onId("w");
    expect().toBeVisible().onId("menu");
}
function DoesNotLeak(page) {
    expect().toBeVisible().onId("menu");
    expect().toHaveText(/^1280x/).onId("w");
}
function Invalid(page) {
    expect(() => page.Resize(0)).toThrow("largura");
    expect(() => page.Resize(800, 1.5)).toThrow("altura");
    expect(() => page.Resize("600")).toThrow("largura");
}
</script>
`,
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Ok() || sum.Passed != 4 {
		t.Fatalf("passed %d, failed %d\n%s", sum.Passed, sum.Failed, out)
	}
}

func TestRunReportsCompileErrorsBeforeOpeningBrowser(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"a_test.pierrot": "<script>\nfunction T(x) {}\n</script>"})
	t.Setenv("PIERROT_BROWSER", "/path/that/does/not/exist")
	_, _, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "a_test.pierrot:1") || !strings.Contains(err.Error(), "there is no a.pierrot") {
		t.Fatalf("err = %v", err)
	}
}

func TestDiscover(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"a_test.pierrot":                "",
		"sub/b_test.pierrot":            "",
		"sub/test.pierrot":              "",
		"sub/_test.pierrot":             "",
		"sub/page.pierrot":              "",
		"sub/c.txt":                     "",
		"node_modules/x/d_test.pierrot": "",
		".hidden/e_test.pierrot":        "",
		"build/f_test.pierrot":          "",
	})
	settings := &entities.Settings{}
	settings.Prd.Build = filepath.Join(root, "build")
	got, err := discover(root, settings, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range got {
		names = append(names, relTo(root, f))
	}
	if strings.Join(names, ",") != "a_test.pierrot,sub/b_test.pierrot" {
		t.Errorf("found %v", names)
	}
	if _, err := discover(root, settings, []string{filepath.Join(root, "sub", "c.txt")}); err == nil {
		t.Error("a file that is not a test should be an error")
	}
	if _, err := discover(root, settings, []string{filepath.Join(root, "missing")}); err == nil {
		t.Error("a missing path should be an error")
	}
}

func TestPierrotURL(t *testing.T) {
	p := &entities.Project{
		Root:  "/p",
		Entry: "/p/src/main.pierrot",
		Pages: []entities.Page{
			{Route: "/", File: "/p/src/pages/home/index.pierrot"},
			{Route: "404", File: "/p/src/pages/errors/index.pierrot"},
			{Route: "/post/[id]", File: "/p/src/pages/post/[id]/index.pierrot"},
			{Route: "/contact", File: "/p/src/pages/contact/index.pierrot"},
		},
	}
	for file, want := range map[string]string{
		"/p/src/main.pierrot":                  "/",
		"/p/src/pages/home/index.pierrot":      "/",
		"/p/src/pages/errors/index.pierrot":    "/404.html",
		"/p/src/pages/post/[id]/index.pierrot": "",
		"/p/src/pages/contact/index.pierrot":   "/contact",
	} {
		url, dyn, err := pierrotURL(p, file)
		if err != nil || url != want || dyn != strings.Contains(file, "[") {
			t.Errorf("%s → %q dyn=%v err=%v; want %q", file, url, dyn, err, want)
		}
	}
	if _, _, err := pierrotURL(p, "/p/src/components/card.pierrot"); err == nil {
		t.Error("a component is not a page, so it should be an error")
	}
}

func TestRunHoverActivatesRealCSSHover(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"menu.html": `<style>
body { margin: 0 }
#menu { width: 200px; height: 40px; background: #ccc }
#panel { visibility: hidden }
#menu:hover + #panel { visibility: visible }
#other { margin-top: 300px }
</style><div id="menu">Services</div><div id="panel">pane</div><div id="other">beyond</div>`,
		"menu_test.pierrot": `<script>
function Opens(page) {
    expect().toBeHidden().onId("panel");
    hover().OnId("menu");
    expect().toBeVisible().onId("panel");
    expect().toHaveCSS("visibility", "visible").onId("panel");
}
function Closes(page) {
    hover().OnId("menu");
    expect().toBeVisible().onId("panel");
    hover().OnId("other");
    expect().toBeHidden().onId("panel");
}
function Unhover(page) {
    hover().OnId("menu");
    expect().toBeVisible().onId("panel");
    unhover();
    expect().toBeHidden().onId("panel");
}
function DoesNotLeak(page) {
    // the previous test ended with the pointer over #menu, which must not carry over
    expect().toBeHidden().onId("panel");
}
function NoSelector(page) {
    hover();
}
function Missing(page) {
    hover().OnId("nowhere");
}
</script>
`,
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 800})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"✓ Opens", "✓ Closes", "✓ Unhover", "✓ DoesNotLeak", "✗ NoSelector", "say which element", "✗ Missing", "could not find #nowhere"} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
	if sum.Passed != 4 || sum.Failed != 2 {
		t.Fatalf("passed %d, failed %d\n%s", sum.Passed, sum.Failed, out)
	}
}

const shotPage = `<style>
body { margin: 0; background: #fff }
#box { width: 120px; height: 60px; background: rgb(200, 30, 30) }
#tall { width: 100px; height: 1600px; background: linear-gradient(rgb(0,0,255), rgb(0,255,0)) }
#anim { width: 50px; height: 50px; background: red; animation: blink 1s infinite }
@keyframes blink { 50% { background: blue } }
</style><div id="box"></div><div id="tall"></div><div id="anim"></div>`

func shotTest(body string) string {
	return "<script>\n" + body + "\n</script>\n"
}

func isolatedHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("PIERROT_HOME", h)
	return h
}

func shotCache(t *testing.T, dir, root string) string {
	t.Helper()
	return filepath.Join(dir, "cache", "screenshots", home.ProjectKey(root))
}

func failureCache(dir, root string) string {
	return filepath.Join(dir, "cache", "screenshot-failures", home.ProjectKey(root))
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestRunScreenshotLifecycle(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "")
	home := isolatedHome(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"s.html": shotPage,
		"s_test.pierrot": shotTest(`
function RedBox(page) {
    expect().toMatchScreenshot("square").onId("box");
}
function RedBoxAgain(page) {
    expect().toMatchScreenshot("square").onId("box");
}
function TallBox(page) {
    expect().toMatchScreenshot("tower").onId("tall");
}
function WholePage(page) {
    expect().toMatchScreenshot("fullpage");
}
function NoAnimation(page) {
    expect().toMatchScreenshot("anim").onId("anim");
    expect().toMatchScreenshot("anim").onId("anim");
}`),
	})
	dir := filepath.Join(shotCache(t, home, root), "s_test")

	checkFirstShotRun(t, root, home, dir)

	// second run: nothing changed, and the baseline survives between runs
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 1000})
	if err != nil || !sum.Ok() || sum.Passed != 5 || strings.Contains(out, "baseline created") {
		t.Fatalf("2nd round: %+v %v\n%s", sum, err, out)
	}

	checkShotFailure(t, root, home)
	checkKeptShotFailure(t, root, home, dir)

	// the next run without the flag deletes what the previous one kept
	sum, out, err = runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^RedBox$"})
	if err != nil || sum.Ok() {
		t.Fatalf("should keep failing: %+v %v\n%s", sum, err, out)
	}
	if exists(failureCache(home, root)) {
		t.Error("a run without --keep-screenshots has to clean the kept failures")
	}

	// --update-snapshots rewrites the baseline
	sum, out, err = runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^RedBox$", UpdateSnapshots: true})
	if err != nil || !sum.Ok() || !strings.Contains(out, "baseline updated") {
		t.Fatalf("update: %+v %v\n%s", sum, err, out)
	}
	sum, out, err = runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^RedBox"})
	if err != nil || !sum.Ok() {
		t.Fatalf("after the update it should pass: %+v %v\n%s", sum, err, out)
	}
	if exists(filepath.Join(root, "__screenshots__")) {
		t.Error("nothing can be written inside the project")
	}
}

func checkFirstShotRun(t *testing.T, root, home, dir string) {
	t.Helper()
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 1000})
	if err != nil || !sum.Ok() || sum.Passed != 5 {
		t.Fatalf("1st round: %+v %v\n%s", sum, err, out)
	}
	if !strings.Contains(out, "baseline created") || !strings.Contains(out, "~/") && !strings.Contains(out, home) {
		t.Errorf("should say that it created the baseline (and where):\n%s", out)
	}
	for _, n := range []string{"square", "tower", "fullpage", "anim"} {
		if !exists(filepath.Join(dir, n+".png")) {
			t.Errorf("missing the baseline %s in %s", n, dir)
		}
	}
	if exists(filepath.Join(root, "__screenshots__")) {
		t.Error("nothing can be written inside the project")
	}
	checkShotSizes(t, dir)
	checkShotColors(t, dir)
}

func checkShotSizes(t *testing.T, dir string) {
	t.Helper()
	for n, want := range map[string][2]int{"square": {120, 60}, "tower": {100, 1600}} {
		f, err := os.Open(filepath.Join(dir, n+".png"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != want[0] || cfg.Height != want[1] {
			t.Errorf("baseline %s: %dx%d (%v), want %v", n, cfg.Width, cfg.Height, err, want)
		}
	}
}

func checkShotColors(t *testing.T, dir string) {
	t.Helper()
	if r, g, b := shotPixel(t, dir, "square", 60, 30); r < 190 || g > 40 || b > 40 {
		t.Errorf("the box should be red, the pixel is (%d,%d,%d)", r, g, b)
	}
	if r, g, b := shotPixel(t, dir, "tower", 50, 3); b < 230 || g > 30 || r > 30 {
		t.Errorf("the top of the tall box should be blue, it is (%d,%d,%d)", r, g, b)
	}
	if r, g, b := shotPixel(t, dir, "tower", 50, 1596); g < 230 || b > 30 || r > 30 {
		t.Errorf("the bottom of the tall box should be green (outside the window), it is (%d,%d,%d)", r, g, b)
	}
}

func shotPixel(t *testing.T, dir, name string, x, y int) (r, g, b uint32) {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ = img.At(x, y).RGBA()
	return r >> 8, g >> 8, b >> 8
}

func checkShotFailure(t *testing.T, root, home string) {
	t.Helper()
	write(t, root, map[string]string{"s.html": strings.Replace(shotPage, "rgb(200, 30, 30)", "rgb(30, 30, 200)", 1)})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^RedBox$"})
	if err != nil || sum.Ok() || sum.Failed != 1 {
		t.Fatalf("the 3rd round should fail: %+v %v\n%s", sum, err, out)
	}
	for _, want := range []string{"differs from the baseline \"square\"", "7200 of 7200 pixels", "pierrot test -u", "pierrot test --keep-screenshots"} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, ".actual.png") || strings.Contains(out, ".diff.png") {
		t.Errorf("without the flag the output should not mention failure files:\n%s", out)
	}
	if exists(failureCache(home, root)) {
		t.Error("without --keep-screenshots nothing can stay in the failures folder")
	}
}

func checkKeptShotFailure(t *testing.T, root, home, dir string) {
	t.Helper()
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^RedBox$", KeepScreenshots: true})
	if err != nil || sum.Ok() {
		t.Fatalf("with --keep-screenshots it should still fail: %+v %v\n%s", sum, err, out)
	}
	fdir := filepath.Join(failureCache(home, root), "s_test")
	for _, n := range []string{"square.actual.png", "square.diff.png"} {
		if !exists(filepath.Join(fdir, n)) {
			t.Errorf("missing %s in %s", n, fdir)
		}
		if !strings.Contains(out, n) {
			t.Errorf("the output should mention %s:\n%s", n, out)
		}
	}
	if strings.Contains(out, "to see the difference") {
		t.Errorf("with the flag the hint is not needed:\n%s", out)
	}
	if r, _, _ := shotPixel(t, dir, "square", 60, 30); r < 190 {
		t.Error("the baseline changed in a run that failed")
	}
}

func TestRunScreenshotBaselinesAreSeparatePerProject(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "")
	home := isolatedHome(t)
	mk := func(color string) string {
		root := t.TempDir()
		write(t, root, map[string]string{
			"s.html":         strings.Replace(shotPage, "rgb(200, 30, 30)", color, 1),
			"s_test.pierrot": shotTest(`function RedBox(page) { expect().toMatchScreenshot("square").onId("box"); }`),
		})
		return root
	}
	a, b := mk("rgb(200, 30, 30)"), mk("rgb(30, 30, 200)")
	for _, root := range []string{a, b} {
		if sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600}); err != nil || !sum.Ok() {
			t.Fatalf("create: %+v %v\n%s", sum, err, out)
		}
	}
	// two projects with the same test file cannot share a baseline: the second does not fail because of the first
	for _, root := range []string{a, b} {
		if sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600}); err != nil || !sum.Ok() {
			t.Fatalf("check: %+v %v\n%s", sum, err, out)
		}
	}
	if shotCache(t, home, a) == shotCache(t, home, b) {
		t.Fatal("different projects have the same cache folder")
	}
}

func TestRunScreenshotMissingBaselineFailsInCI(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "true")
	home := isolatedHome(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"s.html": shotPage,
		"s_test.pierrot": shotTest(`
function RedBox(page) {
    expect().toMatchScreenshot("square").onId("box");
}`),
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600})
	if err != nil || sum.Ok() || !strings.Contains(out, "has no baseline") || !strings.Contains(out, "restore the folder") {
		t.Fatalf("in CI without a baseline it should fail and say how to fix it: %+v %v\n%s", sum, err, out)
	}
	if exists(filepath.Join(shotCache(t, home, root), "s_test", "square.png")) {
		t.Error("in CI the baseline cannot be created silently")
	}
	// -u creates the baseline even in CI
	sum, out, err = runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, UpdateSnapshots: true})
	if err != nil || !sum.Ok() {
		t.Fatalf("with -u it should create it: %+v %v\n%s", sum, err, out)
	}
	// and with the baseline restored from the pipeline cache it passes without -u
	sum, out, err = runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600})
	if err != nil || !sum.Ok() {
		t.Fatalf("with the baseline in the cache it should pass in CI: %+v %v\n%s", sum, err, out)
	}
}

func TestRunScreenshotToleranceSizeAndValidation(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "")
	isolatedHome(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"s.html": shotPage,
		"s_test.pierrot": shotTest(`
function Creates(page) {
    expect().toMatchScreenshot("square").onId("box");
}`),
	})
	if sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600}); err != nil || !sum.Ok() {
		t.Fatalf("setup: %+v %v\n%s", sum, err, out)
	}
	// the element changes size
	write(t, root, map[string]string{
		"s.html": strings.Replace(shotPage, "width: 120px; height: 60px", "width: 130px; height: 60px", 1),
		"s_test.pierrot": shotTest(`
function Size(page) {
    expect().toMatchScreenshot("square").onId("box");
}
function ToleratesEverything(page) {
    expect().toMatchScreenshot("square", { maxDiffRatio: 1 }).onId("box");
}
function BadName(page) {
    expect().toMatchScreenshot("../beyond").onId("box");
}
function BadRatio(page) {
    expect().toMatchScreenshot("square", { maxDiffRatio: 2 }).onId("box");
}
function Missing(page) {
    expect().toMatchScreenshot("x").onId("nowhere");
}`),
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"✗ Size", "different size: baseline 120x60, current 130x60", "✗ BadName", "takes a name", "✗ BadRatio", "between 0 and 1", "✗ Missing", "could not find #nowhere"} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
	// even with maxDiffRatio 1 a different size fails: it is not about pixels
	if strings.Contains(out, "✓ ToleratesEverything") {
		t.Errorf("a different size should never pass:\n%s", out)
	}
	if sum.Failed != 5 {
		t.Errorf("failed %d, want 5\n%s", sum.Failed, out)
	}
	if _, err := os.Stat(filepath.Join(root, "..", "beyond.png")); err == nil {
		t.Error("the name cannot escape the screenshots folder")
	}
}

const focusPage = `<style>
button:focus-visible, a:focus-visible, input:focus-visible, select:focus-visible { outline: 3px solid red }
#panel { display: none }
#menu:focus-within #panel { display: block }
</style>
<button id="b1">um</button>
<button id="dis" disabled>x</button>
<div style="visibility:hidden"><button id="hid">oculto</button></div>
<a id="link" href="#spot">link</a>
<input id="txt">
<select id="sel"><option value="a">a<option value="b">b<option value="c">c</select>
<input type="radio" name="r" id="r1" checked><input type="radio" name="r" id="r2"><input type="radio" name="r" id="r3">
<div id="menu"><button id="mt">menu</button><div id="panel"><button id="pi">item</button></div></div>
<button id="act">ativar</button>
<div id="nofocus">nada</div>
<p id="log"></p>
<script>
document.addEventListener("keydown", (e) => { log.textContent += "[" + e.key + ":" + e.isTrusted + "]" });
act.onclick = () => { log.textContent += "(click)" };
</script>`

func TestRunFocusAndRealKeyboard(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"f.html": focusPage,
		"f_test.pierrot": shotTest(`
function FocusWithoutClicking(page) {
    focus().OnId("b1");
    expect().toBeFocused().onId("b1");
    expect().toHaveCSS("outline-style", "solid").onId("b1");
}
function FocusOpensTheMenuThroughFocusWithin(page) {
    expect().toBeHidden().onId("panel");
    focus().OnId("mt");
    expect().toBeVisible().onId("panel");
    unfocus();
    expect().toBeHidden().onId("panel");
}
function UnfocusRemovesTheFocus(page) {
    focus().OnId("txt");
    expect().toHaveCount(1).onSelector(":focus");
    unfocus();
    expect().toHaveCount(0).onSelector(":focus");
}
function TabFollowsTheRealFocusOrder(page) {
    press("Tab");
    expect().toBeFocused().onId("b1");
    press("Tab");
    expect().toBeFocused().onId("link");
    press("Tab");
    expect().toBeFocused().onId("txt");
    press("Tab");
    expect().toBeFocused().onId("sel");
    press("Tab");
    expect().toBeFocused().onId("r1");
    press("Tab");
    expect().toBeFocused().onId("mt");
    expect().toBeVisible().onId("panel");
    press("Tab");
    expect().toBeFocused().onId("pi");
    press("Tab");
    expect().toBeFocused().onId("act");
}
function ShiftTabGoesBack(page) {
    focus().OnId("act");
    press("Shift+Tab");
    // the panel only opens with focus inside the menu: #pi cannot be focused from outside
    expect().toBeFocused().onId("mt");
    press("Shift+Tab");
    expect().toBeFocused().onId("r1");
}
function TabSeveralTimes(page) {
    press("Tab", 3);
    expect().toBeFocused().onId("txt");
}
function KeysAreTrusted(page) {
    focus().OnId("b1");
    press("Tab");
    press("x");
    expect().toHaveText("[Tab:true][x:true]").onId("log");
}
function EnterAndSpaceActivateTheButton(page) {
    focus().OnId("act");
    press("Enter");
    expect().toHaveText("[Enter:true](click)").onId("log");
    press("Space");
    expect().toHaveText("[Enter:true](click)[ :true](click)").onId("log");
}
function EnterFollowsTheLink(page) {
    focus().OnId("link");
    press("Enter");
    expect().toBeOnUrl(/#spot$/);
}
function TypesInTheField(page) {
    focus().OnId("txt");
    press("h");
    press("i");
    expect().toHaveValue("hi").onId("txt");
    press("Shift+h");
    expect().toHaveValue("hiH").onId("txt");
    press("Backspace");
    expect().toHaveValue("hi").onId("txt");
}
function ArrowsInASelect(page) {
    focus().OnId("sel");
    press("ArrowDown");
    expect().toHaveValue("b").onId("sel");
    press("ArrowDown");
    expect().toHaveValue("c").onId("sel");
    press("ArrowUp");
    expect().toHaveValue("b").onId("sel");
}
function ArrowsInARadioGroup(page) {
    focus().OnId("r1");
    press("ArrowDown");
    expect().toExist().onSelector("#r2:checked");
    press("ArrowDown");
    expect().toExist().onSelector("#r3:checked");
}
function FocusDoesNotLeakBetweenTests(page) {
    expect().toHaveCount(0).onSelector(":focus");
}
function FocusOnDivWithoutTabindex(page) {
    focus().OnId("nofocus");
}
function Disabled(page) {
    focus().OnId("dis");
}
function UnknownKey(page) {
    press("Foo");
}
function UnknownModifier(page) {
    press("Hyper+a");
}
function InvalidRepeat(page) {
    press("a", 0);
}`),
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 800})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"✗ FocusOnDivWithoutTabindex", "cannot take the focus",
		"✗ Disabled", "is disabled",
		"✗ UnknownKey", "unknown key",
		"✗ UnknownModifier", "unknown modifier",
		"✗ InvalidRepeat", "integer from 1 to 1000",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
	if sum.Failed != 5 || sum.Passed != 13 {
		t.Fatalf("passed %d (want 13), failed %d (want 5)\n%s", sum.Passed, sum.Failed, out)
	}
}

func TestRunKeyboardWaitsForCSSTransitions(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"m.html": `<style>
/* the panel only becomes visible 0.4s after focus: a Tab before that skips the item */
#panel { visibility: hidden; transition: visibility 0s linear .4s }
#menu:focus-within #panel { visibility: visible }
@keyframes pulse { to { opacity: .5 } }
#pulse { animation: pulse 1s infinite }
</style><div id="pulse">infinito</div>
<div id="menu"><button id="mt">menu</button><div id="panel"><button id="item">item</button></div></div><button id="later">later</button>`,
		"m_test.pierrot": shotTest(`
function TabEntersTheMenuRightAfterFocus(page) {
    focus().OnId("mt");
    press("Tab");
    expect().toBeFocused().onId("item");
    press("Tab");
    expect().toBeFocused().onId("later");
}
function HoverAlsoWaits(page) {
    hover().OnId("mt");
    unhover();
}`),
	})
	// several rounds: without the wait, Tab skipped the item now and then
	for i := 0; i < 3; i++ {
		sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 1500})
		if err != nil || !sum.Ok() || sum.Passed != 2 {
			t.Fatalf("round %d: %+v %v\n%s", i, sum, err, out)
		}
	}
}

func TestRunRealClick(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"c.html": `<style>
body { margin: 0 }
button:focus-visible { outline: 3px solid red }
#cover { position: fixed; left: 0; top: 80px; width: 300px; height: 40px; background: #0006 }
#spot { position: absolute; top: 80px; left: 10px }
</style>
<button id="b">tap</button> <input id="i"> <input type="checkbox" id="c"> <a id="l" href="#ok">link</a>
<button id="spot">under</button><div id="cover"></div><p id="log"></p>
<script>
for (const t of ["mousedown", "mouseup", "click"]) document.addEventListener(t, (e) => { log.textContent += "[" + t + ":" + e.isTrusted + "]" }, true);
</script>`,
		"c_test.pierrot": shotTest(`
function RealClickIsTrusted(page) {
    click().OnId("b").Real();
    expect().toHaveText("[mousedown:true][mouseup:true][click:true]").onId("log");
}
function SimulatedClickIsNot(page) {
    click().OnId("b");
    expect().toContainText("[click:false]").onId("log");
}
function MouseDoesNotShowFocusVisibleOnTheButton(page) {
    click().OnId("b").Real();
    expect().toBeFocused().onId("b");
    expect().toHaveCSS("outline-style", "none").onId("b");
}
function SimulatedClickShowsFocusVisible(page) {
    // the difference that justifies .Real(): a simulated click makes the button look keyboard-focused
    click().OnId("b");
    expect().toBeFocused().onId("b");
    expect().toHaveCSS("outline-style", "solid").onId("b");
}
function RealClickFocusesTheField(page) {
    click().OnId("i").Real();
    expect().toBeFocused().onId("i");
    press("o");
    press("i");
    expect().toHaveValue("oi").onId("i");
}
function RealClickChecksTheCheckbox(page) {
    click().OnId("c").Real();
    expect().toExist().onSelector("#c:checked");
    click().OnId("c").Real();
    expect().toNotExist().onSelector("#c:checked");
}
function RealClickFollowsTheLink(page) {
    click().OnId("l").Real();
    expect().toBeOnUrl(/#ok$/);
}
function CoverBlocksTheRealClick(page) {
    click().OnId("spot").Real();
}
function CoverDoesNotBlockTheSimulated(page) {
    click().OnId("spot");
    expect().toContainText("[click:false]").onId("log");
}
function PointerResetsWhenAnotherTestStarts(page) {
    expect().toHaveText("").onId("log");
}`),
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 800})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"✗ CoverBlocksTheRealClick", "#spot is covered by <div#cover>", "a real click would land on it"} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
	if sum.Failed != 1 || sum.Passed != 9 {
		t.Fatalf("passed %d (want 9), failed %d (want 1)\n%s", sum.Passed, sum.Failed, out)
	}
}

func TestRunSkipsEmptyTestFilesInsteadOfFailingEverything(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"ok_test.pierrot":          shotTest("function Sum() { expect(1 + 1).toBe(2) }"),
		"blank_test.pierrot":       "",
		"spaces_test.pierrot":      "  \n\t\n",
		"sub/good_test.pierrot":    "\ufeff\n",
		"sub/another_test.pierrot": shotTest("function Double() { expect(2 * 2).toBe(4) }"),
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err != nil {
		t.Fatalf("empty files cannot bring the run down: %v", err)
	}
	if !sum.Ok() || sum.Passed != 2 || sum.Failed != 0 {
		t.Fatalf("passed %d, failed %d\n%s", sum.Passed, sum.Failed, out)
	}
	for _, want := range []string{
		"warning: blank_test.pierrot is empty, so it was skipped",
		"warning: spaces_test.pierrot is empty, so it was skipped",
		"warning: sub/good_test.pierrot is empty, so it was skipped",
		"✓ Sum", "✓ Double", "Skipped:  3 empty file(s)", "Files:    2",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
}

func TestRunWithOnlyEmptyTestFilesIsAnError(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"a_test.pierrot": "", "b_test.pierrot": "\n"})
	_, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "no tests to run") || !strings.Contains(err.Error(), "all 2 test files") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "warning: a_test.pierrot is empty") {
		t.Errorf("should warn about each file:\n%s", out)
	}

	write(t, root, map[string]string{"a_test.pierrot": ""})
	_, _, err = runTests(t, root, nil, entities.TestOptions{Paths: []string{filepath.Join(root, "a_test.pierrot")}})
	if err == nil || !strings.Contains(err.Error(), "a_test.pierrot is empty") {
		t.Fatalf("a single file: err = %v", err)
	}
}

func TestRunEmptyFileDoesNotHideRealCompileErrors(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"blank_test.pierrot": "",
		"bad_test.pierrot":   "<h1>no script</h1>",
	})
	_, _, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "bad_test.pierrot:1") || !strings.Contains(err.Error(), "needs a <script> block") {
		t.Fatalf("the real error has to keep showing: %v", err)
	}
	if strings.Contains(err.Error(), "blank_test.pierrot") {
		t.Errorf("the empty file is not an error: %v", err)
	}
}

func TestRunScriptWithoutTestsStillFails(t *testing.T) {
	// a <script> without any test function is usually a mistake (everything starts with _), so it is still an error
	root := t.TempDir()
	write(t, root, map[string]string{"x_test.pierrot": "<script>\n</script>\n"})
	_, _, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "no test functions") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunToHaveNoBrokenAssets(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`
	write(t, root, map[string]string{
		"good.svg":  svg,
		"good.html": `<style>.a { background: url(/good.svg) }</style><img src="good.svg" alt=""><div class="a">x</div>`,
		"bad.html":  `<img src="absent.svg" alt=""><img src="good.svg" alt="">`,
		"css.html":  `<style>.a { background: url(/absent-from-css.png); width: 5px; height: 5px }</style><div class="a">x</div>`,
		"good_test.pierrot": shotTest(`
function NoneBroken(page) {
    expect().toHaveNoBrokenAssets();
}`),
		"bad_test.pierrot": shotTest(`
function BrokenImage(page) {
    expect().toHaveNoBrokenAssets();
}`),
		"css_test.pierrot": shotTest(`
function BrokenCssResource(page) {
    expect().toHaveNoBrokenAssets();
}`),
	})
	sum, out, err := runTests(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 700})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"✓ NoneBroken",
		"✗ BrokenImage", "1 broken resource(s): absent.svg",
		"✗ BrokenCssResource", "/absent-from-css.png (HTTP 404)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
	if sum.Passed != 1 || sum.Failed != 2 {
		t.Fatalf("passed %d, failed %d\n%s", sum.Passed, sum.Failed, out)
	}
}
