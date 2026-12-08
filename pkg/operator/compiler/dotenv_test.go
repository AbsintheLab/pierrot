package compiler

import (
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func envSite(home string, extra map[string]string) map[string]string {
	files := map[string]string{
		".env": "API_URL=https://used.example\nUNUSED_VALUE=value-that-must-not-leak\nOUTRA=other-unused\nSTRIPE_SECRET=sk-test\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	return siteWith(`.x{margin:1px}`, home, files)
}

func withEnv(minify bool) func(*entities.Settings) {
	return func(s *entities.Settings) {
		s.Dev.Dotenv = "./.env"
		s.Prd.Minify = minify
	}
}

func TestDotenvOnlyEmbedsUsedVariables(t *testing.T) {
	for _, minify := range []bool{true, false} {
		res, diags := projectWith(t, envSite("<script>\n const api = get.Dotenv(\"API_URL\");\n function f() { fetch(api); }\n</script><button @click={f}>${api}</button>", nil), withEnv(minify))
		if len(diags) > 0 {
			t.Fatalf("minify=%v diags: %v", minify, diags)
		}
		out := allOutput(res)
		if !strings.Contains(out, "used.example") {
			t.Errorf("minify=%v: the used variable was not embedded", minify)
		}
		for _, leak := range []string{"value-that-must-not-leak", "other-unused", "sk-test", "UNUSED_VALUE", "STRIPE_SECRET"} {
			if strings.Contains(out, leak) {
				t.Errorf("minify=%v: %q leaked into the build", minify, leak)
			}
		}
	}
}

func TestDotenvIgnoresCallsInComments(t *testing.T) {
	home := "<script>\n // const a = get.Dotenv(\"UNUSED_VALUE\");\n // const b = get.Dotenv(\"MISSING\");\n /* get.Dotenv(\"OTHER\") */\n const api = get.Dotenv(\"API_URL\");\n function f() { fetch(api); }\n</script><button @click={f}>x</button>"
	res, diags := projectWith(t, envSite(home, nil), withEnv(false))
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	out := allOutput(res)
	for _, leak := range []string{"value-that-must-not-leak", "other-unused"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked from inside a comment", leak)
		}
	}
}

func TestDotenvInsideTemplateLiteral(t *testing.T) {
	home := "<script>\n const u = `${get.Dotenv(\"API_URL\")}/x`;\n function f() { fetch(u); }\n</script><button @click={f}>x</button>"
	res, diags := projectWith(t, envSite(home, nil), withEnv(true))
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	if out := allOutput(res); !strings.Contains(out, "used.example") || strings.Contains(out, "get.Dotenv") {
		t.Errorf("get.Dotenv inside a template literal was not replaced")
	}
}

func TestDotenvFileInAssetsIsNeverCopied(t *testing.T) {
	extra := map[string]string{
		"src/assets/.env":       "UNUSED_VALUE=value-that-must-not-leak\n",
		"src/assets/.env.local": "OTHER=other-unused\n",
		"src/assets/ok.txt":     "publico",
	}
	res, diags := projectWith(t, envSite("<p>oi</p>", extra), withEnv(true))
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	out := allOutput(res)
	if strings.Contains(out, "value-that-must-not-leak") || strings.Contains(out, "other-unused") {
		t.Error("an .env file from assets/ was copied to the build")
	}
	if !strings.Contains(out, "publico") {
		t.Error("the rest of assets/ should still be copied")
	}
	var warned bool
	for _, w := range res.Warnings {
		warned = warned || strings.Contains(w, ".env")
	}
	if !warned {
		t.Errorf("missing the warning about the skipped .env file: %v", res.Warnings)
	}
}

func TestDotenvWarnsOnSecretLookingNames(t *testing.T) {
	home := "<script>\n const k = get.Dotenv(\"STRIPE_SECRET\");\n const a = get.Dotenv(\"API_URL\");\n function f() { fetch(k + a); }\n</script><button @click={f}>x</button>"
	res, diags := projectWith(t, envSite(home, nil), withEnv(true))
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	var secret, plain int
	for _, w := range res.Warnings {
		if strings.Contains(w, "STRIPE_SECRET") {
			secret++
		}
		if strings.Contains(w, "API_URL") {
			plain++
		}
	}
	if secret != 1 || plain != 0 {
		t.Errorf("warnings: STRIPE_SECRET=%d (want 1), API_URL=%d (want 0): %v", secret, plain, res.Warnings)
	}
}

func TestElseWithConditionIsAnError(t *testing.T) {
	_, diags := projectWith(t, siteWith(`.x{margin:1px}`, "<script>\n let a = 1;\n</script>@if a == 1\n<p>one</p>\n@else if a == 2\n<p>two</p>\n@end", nil), nil)
	var found bool
	for _, d := range diags {
		found = found || strings.Contains(d.Msg, "there is no @else if")
	}
	if !found {
		t.Errorf("@else with a condition should be an error: %v", diags)
	}
}
