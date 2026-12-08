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

	"github.com/AbsintheLab/pierrot/pkg/errors"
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

// httpGet downloads rawURL, which has to use the scheme and host of base, and
// follows at most three redirects that stay on that host. A packument decides
// where the tarball comes from, and this keeps a crafted one from sending the
// installer to an arbitrary server. Bodies larger than maxBytes are rejected,
// accept sets the Accept header when it is not empty, and a 404 becomes
// errors.ErrNotFound so callers can write their own message for a missing
// package.
func httpGet(rawURL, base, accept string, maxBytes int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	b, berr := url.Parse(base)
	if err != nil || berr != nil || u.Scheme != b.Scheme || u.Host != b.Host {
		return nil, errors.URLNotAllowed(rawURL, base)
	}
	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || req.URL.Scheme != b.Scheme || req.URL.Host != b.Host {
				return errors.RedirectNotAllowed(req.URL.Host)
			}
			return nil
		},
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, http.NoBody)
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
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.ErrNotFound
	}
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

// Packument is the part of the registry's package document the installer
// reads: the dist-tags (latest, next...) and, for each version, its
// dependencies and where to download the tarball, with its integrity.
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
		return nil, errors.InvalidPackageName(name)
	}
	base := registryURL()
	data, err := httpGet(base+"/"+strings.Replace(name, "/", "%2F", 1), base, "application/vnd.npm.install-v1+json", maxMeta)
	if errors.Is(err, errors.ErrNotFound) {
		return nil, errors.PackageNotFound(name)
	}
	if err != nil {
		return nil, errors.Registry(name, err)
	}
	var p Packument
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, errors.RegistryResponse(name, err)
	}
	if len(p.Versions) == 0 {
		return nil, errors.NoVersions(name)
	}
	return &p, nil
}

func fetchTarball(tarballURL string) ([]byte, error) {
	data, err := httpGet(tarballURL, registryURL(), "", maxTarball)
	if err != nil {
		return nil, errors.Download(tarballURL, err)
	}
	return data, nil
}

var reGithubPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// GithubPackageName finds the npm name published from a GitHub repository. It
// reads package.json from the root of the repository at ref (a version tag or
// HEAD) and returns its "name". That is how `pierrot download
// github.com/owner/repo` turns a link into a registry package: the tarball
// still comes from the npm registry, never from GitHub, so it goes through the
// same integrity check as any other library.
func GithubPackageName(owner, repo, ref string) (string, error) {
	if !reGithubPart.MatchString(owner) || !reGithubPart.MatchString(repo) || !reGithubPart.MatchString(ref) {
		return "", errors.GithubRef(owner, repo, ref)
	}
	base := githubRawURL()
	data, err := httpGet(fmt.Sprintf("%s/%s/%s/%s/package.json", base, owner, repo, ref), base, "", 1<<20)
	if errors.Is(err, errors.ErrNotFound) {
		return "", errors.GithubNoPackageJSON(owner, repo, ref)
	}
	if err != nil {
		return "", errors.GithubPackageJSON(owner, repo, err)
	}
	var pj struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &pj); err != nil || !ValidName(pj.Name) {
		return "", errors.GithubPackageName(owner, repo)
	}
	return pj.Name, nil
}
