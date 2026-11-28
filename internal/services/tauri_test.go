package services

import (
	"slices"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

const invokePage = `<script>
    let msg = "";
    async function abrir() { msg = await tauri.Invoke("ola", { nome: "x" }); }
</script>
<button @click={abrir}>ler</button>
<p>${msg}</p>`

// tauri.Invoke vira tInvoke do runtime e a CSP libera o IPC do Tauri.
func TestTauriInvoke(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": invokePage,
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	var html, js string
	for _, o := range res.Outputs {
		if o.Name == "index.html" {
			html = string(o.Document)
		}
		if strings.HasSuffix(o.Name, ".js") {
			js += string(o.Document)
		}
	}
	if !strings.Contains(html, "connect-src http://ipc.localhost ipc:") {
		t.Errorf("CSP sem o IPC do Tauri: %s", html)
	}
	if !strings.Contains(html+js, ".core.invoke(") || strings.Contains(html+js, "tauri.Invoke(") {
		t.Errorf("tauri.Invoke não foi reescrito para o runtime")
	}
}

// Sem tauri.Invoke, a CSP não muda.
func TestNoTauriNoIPC(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<h1>oi</h1>",
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	for _, o := range res.Outputs {
		if strings.Contains(string(o.Document), "ipc:") {
			t.Fatalf("CSP com ipc: sem uso do Tauri (%s)", o.Name)
		}
	}
}

func TestUnknownTauriMember(t *testing.T) {
	_, diags := project(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>tauri.Nada();</script><p>x</p>",
	})
	if !hasDiag(diags, "tauri.Nada não existe") {
		t.Fatalf("esperava erro de API desconhecida: %v", diags)
	}
}

const fallbackLayout = `<script>
    import { Home } from "./pages/home/index.pierrot";
    import { Errors } from "./pages/errors/index.pierrot";
    set.Default(Home);
    set.Fallback(Errors);
</script>
<Page />`

func buildNames(t *testing.T, tauri bool) ([]string, []string) {
	t.Helper()
	res, diags := projectWith(t, map[string]string{
		"src/main.pierrot":                  fallbackLayout,
		"src/pages/home/index.pierrot":      "<h1>oi</h1>",
		"src/pages/errors/index.pierrot":    "<h1>404</h1>",
		"src/pages/post/[id]/index.pierrot": "<h1>post</h1>",
	}, func(s *entities.Settings) {
		s.Prd.Domain = "https://x.com"
		s.Prd.Tauri = tauri
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	var names []string
	for _, o := range res.Outputs {
		names = append(names, o.Name)
	}
	return names, res.Warnings
}

// No Tauri não sai nada que só serve a hospedagem web.
func TestTauriBuildOmitsWebHostingFiles(t *testing.T) {
	web, _ := buildNames(t, false)
	for _, want := range []string{"404.html", "_redirects", "nginx.conf", "sitemap.xml"} {
		if !slices.Contains(web, want) {
			t.Fatalf("build web sem %s (premissa do teste): %v", want, web)
		}
	}
	desk, warns := buildNames(t, true)
	for _, bad := range []string{"404.html", "_redirects", "nginx.conf", "sitemap.xml", "_headers"} {
		if slices.Contains(desk, bad) {
			t.Errorf("build tauri gerou %s", bad)
		}
	}
	if !slices.Contains(desk, "index.html") {
		t.Errorf("build tauri sem index.html: %v", desk)
	}
	if slices.ContainsFunc(warns, func(w string) bool { return strings.Contains(w, "rotas dinâmicas") }) {
		t.Errorf("aviso inesperado de rota dinâmica (sem i18n já funciona): %v", warns)
	}
}

// No Tauri, o index.html leva o roteador das rotas dinâmicas (no web ele fica no 404.html).
func TestTauriIndexRoutesDynamic(t *testing.T) {
	doc := func(tauri bool) string {
		res, diags := projectWith(t, map[string]string{
			"src/main.pierrot":                  fallbackLayout,
			"src/pages/home/index.pierrot":      "<h1>oi</h1>",
			"src/pages/errors/index.pierrot":    "<h1>404</h1>",
			"src/pages/post/[id]/index.pierrot": "<h1>post</h1>",
		}, func(s *entities.Settings) { s.Prd.Tauri = tauri })
		if len(diags) > 0 {
			t.Fatal(diags)
		}
		for _, o := range res.Outputs {
			if o.Name == "index.html" && o.Path == "" {
				return string(o.Document)
			}
		}
		t.Fatal("sem index.html")
		return ""
	}
	if d := doc(true); !strings.Contains(d, `location.replace(r[1]+"?_p="`) || !strings.Contains(d, "sha256-") {
		t.Errorf("index.html do Tauri sem o roteador: %s", d)
	}
	if d := doc(false); strings.Contains(d, "location.replace") {
		t.Errorf("index.html web não deveria ter o roteador: %s", d)
	}
}

// Com i18n, o index.html da raiz do Tauri faz o papel do 404.html: idioma +
// rotas dinâmicas, sem encaminhar para /<idioma>/404.html (que não existe).
func TestTauriI18nRootRouter(t *testing.T) {
	extra := map[string]string{"src/pages/post/[id]/index.pierrot": "<script>\n let id = get.Param(\"id\");\n</script><p>${i18n.post} ${id}</p>"}
	res, diags := projectWith(t, i18nSite(`<p>x</p>`, extra), func(s *entities.Settings) { s.Prd.Tauri = true })
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	root, ok := outputAt(res, "", "index.html")
	if !ok {
		t.Fatal("faltou o index.html da raiz")
	}
	for _, want := range []string{`location.replace("/"+D+q+`, `/en/post/[id]/`, `/pt-br/post/[id]/`, "<a href=/pt-br/>"} {
		if !strings.Contains(root, want) {
			t.Errorf("raiz sem %q:\n%s", want, root)
		}
	}
	if strings.Contains(root, "404.html") {
		t.Errorf("raiz do Tauri não deveria apontar para 404.html: %s", root)
	}
	for _, o := range res.Outputs {
		if o.Name == "404.html" {
			t.Errorf("gerou %s/404.html", o.Path)
		}
	}
}
