package services

import (
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func envSite(home string, extra map[string]string) map[string]string {
	files := map[string]string{
		".env": "API_URL=https://usado.exemplo\nSEGREDO_NAO_USADO=valor-que-nao-pode-vazar\nOUTRA=outro-nao-usado\nSTRIPE_SECRET=sk-teste\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	return siteWith(`.x{margin:1px}`, home, files)
}

func withEnv(minify bool) func(*entities.Settings) {
	return func(s *entities.Settings) {
		s.Dev.SetDotenv("./.env")
		s.Prd.SetMinify(minify)
	}
}

func TestDotenvOnlyEmbedsUsedVariables(t *testing.T) {
	for _, minify := range []bool{true, false} {
		res, diags := projectWith(t, envSite("<script>\n const api = get.Dotenv(\"API_URL\");\n function f() { fetch(api); }\n</script><button @click={f}>${api}</button>", nil), withEnv(minify))
		if len(diags) > 0 {
			t.Fatalf("minify=%v diags: %v", minify, diags)
		}
		out := allOutput(res)
		if !strings.Contains(out, "usado.exemplo") {
			t.Errorf("minify=%v: a variável usada não foi embutida", minify)
		}
		for _, leak := range []string{"valor-que-nao-pode-vazar", "outro-nao-usado", "sk-teste", "SEGREDO_NAO_USADO", "STRIPE_SECRET"} {
			if strings.Contains(out, leak) {
				t.Errorf("minify=%v: %q vazou para o build", minify, leak)
			}
		}
	}
}

func TestDotenvIgnoresCallsInComments(t *testing.T) {
	home := "<script>\n // const a = get.Dotenv(\"SEGREDO_NAO_USADO\");\n // const b = get.Dotenv(\"NAO_EXISTE\");\n /* get.Dotenv(\"OUTRA\") */\n const api = get.Dotenv(\"API_URL\");\n function f() { fetch(api); }\n</script><button @click={f}>x</button>"
	res, diags := projectWith(t, envSite(home, nil), withEnv(false))
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	out := allOutput(res)
	for _, leak := range []string{"valor-que-nao-pode-vazar", "outro-nao-usado"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q vazou de dentro de um comentário", leak)
		}
	}
}

func TestDotenvInsideTemplateLiteral(t *testing.T) {
	home := "<script>\n const u = `${get.Dotenv(\"API_URL\")}/x`;\n function f() { fetch(u); }\n</script><button @click={f}>x</button>"
	res, diags := projectWith(t, envSite(home, nil), withEnv(true))
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	if out := allOutput(res); !strings.Contains(out, "usado.exemplo") || strings.Contains(out, "get.Dotenv") {
		t.Errorf("get.Dotenv dentro de template literal não foi trocado")
	}
}

func TestDotenvFileInAssetsIsNeverCopied(t *testing.T) {
	extra := map[string]string{
		"src/assets/.env":       "SEGREDO_NAO_USADO=valor-que-nao-pode-vazar\n",
		"src/assets/.env.local": "OUTRA=outro-nao-usado\n",
		"src/assets/ok.txt":     "publico",
	}
	res, diags := projectWith(t, envSite("<p>oi</p>", extra), withEnv(true))
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	out := allOutput(res)
	if strings.Contains(out, "valor-que-nao-pode-vazar") || strings.Contains(out, "outro-nao-usado") {
		t.Error("um arquivo .env de assets/ foi copiado para o build")
	}
	if !strings.Contains(out, "publico") {
		t.Error("o resto de assets/ deveria continuar sendo copiado")
	}
	var warned bool
	for _, w := range res.Warnings {
		warned = warned || strings.Contains(w, ".env")
	}
	if !warned {
		t.Errorf("faltou o aviso de arquivo .env ignorado: %v", res.Warnings)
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
		t.Errorf("avisos: STRIPE_SECRET=%d (quer 1), API_URL=%d (quer 0): %v", secret, plain, res.Warnings)
	}
}

func TestElseWithConditionIsAnError(t *testing.T) {
	_, diags := projectWith(t, siteWith(`.x{margin:1px}`, "<script>\n let a = 1;\n</script>@if a == 1\n<p>um</p>\n@else if a == 2\n<p>dois</p>\n@end", nil), nil)
	var found bool
	for _, d := range diags {
		found = found || strings.Contains(d.Msg, "@else if não existe")
	}
	if !found {
		t.Errorf("@else com condição deveria dar erro: %v", diags)
	}
}
