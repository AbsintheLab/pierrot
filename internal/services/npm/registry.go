package npm

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	defaultRegistry  = "https://registry.npmjs.org"
	defaultGithubRaw = "https://raw.githubusercontent.com"
	maxMeta          = 64 << 20
	maxTarball       = 100 << 20
)

func registryURL() string {
	if v := os.Getenv("PIERROT_REGISTRY"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return defaultRegistry
}

func githubRawURL() string {
	if v := os.Getenv("PIERROT_GITHUB_RAW"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return defaultGithubRaw
}

var reNpmName = regexp.MustCompile(`^(@[A-Za-z0-9~][A-Za-z0-9._~-]*/)?[A-Za-z0-9~][A-Za-z0-9._~-]*$`)

func ValidName(n string) bool { return len(n) <= 214 && reNpmName.MatchString(n) }

func httpGet(rawURL, base, accept string, max int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	b, berr := url.Parse(base)
	if err != nil || berr != nil || u.Scheme != b.Scheme || u.Host != b.Host {
		return nil, fmt.Errorf("endereço não permitido: %s", rawURL)
	}
	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || req.URL.Scheme != b.Scheme || req.URL.Host != b.Host {
				return fmt.Errorf("redirecionamento não permitido para %s", req.URL.Host)
			}
			return nil
		},
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pierrot")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d em %s", resp.StatusCode, rawURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("resposta maior que %d bytes", max)
	}
	return data, nil
}

var errNotFound = fmt.Errorf("não encontrado")

type Packument struct {
	Name     string            `json:"name"`
	DistTags map[string]string `json:"dist-tags"`
	Versions map[string]struct {
		Dependencies map[string]string `json:"dependencies"`
		Dist         struct {
			Tarball   string `json:"tarball"`
			Integrity string `json:"integrity"`
		} `json:"dist"`
	} `json:"versions"`
}

func (p *Packument) VersionList() []string {
	out := make([]string, 0, len(p.Versions))
	for v := range p.Versions {
		out = append(out, v)
	}
	return out
}

func FetchPackument(name string) (*Packument, error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("nome de pacote inválido: %q", name)
	}
	base := registryURL()
	data, err := httpGet(base+"/"+strings.Replace(name, "/", "%2F", 1), base, "application/vnd.npm.install-v1+json", maxMeta)
	if err == errNotFound {
		return nil, fmt.Errorf("pacote %q não existe no registro npm", name)
	}
	if err != nil {
		return nil, fmt.Errorf("registro npm (%s): %w", name, err)
	}
	var p Packument
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("resposta inválida do registro para %s: %w", name, err)
	}
	if len(p.Versions) == 0 {
		return nil, fmt.Errorf("pacote %q não tem versões publicadas", name)
	}
	return &p, nil
}

func fetchTarball(tarballURL string) ([]byte, error) {
	data, err := httpGet(tarballURL, registryURL(), "", maxTarball)
	if err != nil {
		return nil, fmt.Errorf("baixando %s: %w", tarballURL, err)
	}
	return data, nil
}

var reGithubPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func GithubPackageName(owner, repo, ref string) (string, error) {
	if !reGithubPart.MatchString(owner) || !reGithubPart.MatchString(repo) || !reGithubPart.MatchString(ref) {
		return "", fmt.Errorf("caminho do GitHub inválido: %s/%s@%s", owner, repo, ref)
	}
	base := githubRawURL()
	data, err := httpGet(fmt.Sprintf("%s/%s/%s/%s/package.json", base, owner, repo, ref), base, "", 1<<20)
	if err == errNotFound {
		return "", fmt.Errorf("github.com/%s/%s (%s) não tem package.json na raiz: use o nome do pacote npm (pierrot get nome@versão)", owner, repo, ref)
	}
	if err != nil {
		return "", fmt.Errorf("lendo package.json de github.com/%s/%s: %w", owner, repo, err)
	}
	var pj struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &pj); err != nil || !ValidName(pj.Name) {
		return "", fmt.Errorf("package.json de github.com/%s/%s sem nome válido", owner, repo)
	}
	return pj.Name, nil
}
