package errors

import (
	stderrors "errors"
	"fmt"
	"strings"
)

func InvalidPackageName(name string) error {
	return fmt.Errorf("%q is not a valid npm package name (expected something like chart.js or @scope/name)", name)
}

func PackageNotFound(name string) error {
	return fmt.Errorf("package %q does not exist in the npm registry", name)
}

func Registry(name string, err error) error {
	return fmt.Errorf("could not fetch %q from the npm registry: %w", name, err)
}

func RegistryResponse(name string, err error) error {
	return fmt.Errorf("the npm registry sent an unreadable answer for %q: %w", name, err)
}

func NoVersions(name string) error {
	return fmt.Errorf("package %q has no published versions", name)
}

func VersionNotPublished(name, version string) error {
	return fmt.Errorf("%s@%s is not published in the npm registry", name, version)
}

func NoIntegrity(name, version string) error {
	return fmt.Errorf("%s@%s: the registry gives no sha512 integrity hash for it, and Pierrot does not install a package it cannot verify", name, version)
}

func IntegrityChanged(name, version string) error {
	return fmt.Errorf("%s@%s: the integrity hash in the registry differs from the one pinned in lib, so the published files changed after they were locked; delete that lib entry only if you trust the change", name, version)
}

func IntegrityMismatch(name, version, want, got string) error {
	return fmt.Errorf("%s@%s: the downloaded tarball does not match the integrity hash from the registry (expected %s, got %s)", name, version, want, got)
}

func Unpack(name, version string, err error) error {
	return fmt.Errorf("could not unpack %s@%s: %w", name, version, err)
}

func GithubRef(owner, repo, ref string) error {
	return fmt.Errorf("github.com/%s/%s@%s is not a valid GitHub reference: owner, repository and tag can only use letters, digits, '.', '_' and '-'", owner, repo, ref)
}

func GithubNoPackageJSON(owner, repo, ref string) error {
	return fmt.Errorf("github.com/%s/%s has no package.json at the root of %s, so its npm name is unknown: download it by the npm name instead (pierrot download name@version)", owner, repo, ref)
}

func GithubPackageJSON(owner, repo string, err error) error {
	return fmt.Errorf("could not read package.json from github.com/%s/%s: %w", owner, repo, err)
}

func GithubPackageName(owner, repo string) error {
	return fmt.Errorf(`the package.json of github.com/%s/%s has no valid npm "name"`, owner, repo)
}

func GithubLink(link string) error {
	return fmt.Errorf("%q is not a GitHub repository link: use github.com/owner/repo, optionally followed by @v1.2.3", link)
}

func GithubVersion(version string) error {
	return fmt.Errorf("%q is not a version tag: GitHub links only take version tags such as v1.2.3; for a version range, use the npm name (pierrot download name@^1.2)", version)
}

func VersionSpec(name, spec string) error {
	return fmt.Errorf("%s: %q is not a version, a dist-tag such as latest, or a version range such as ^1.2", name, spec)
}

func NoMatchingVersion(name, spec string) error {
	return fmt.Errorf("%s: no published version satisfies %q", name, spec)
}

func ResolveLoop(steps int) error {
	return fmt.Errorf("dependency resolution did not settle after %d steps: the version requirements keep replacing each other", steps)
}

func UnsupportedDependency(name, version, dep, spec string) error {
	return fmt.Errorf("%s@%s depends on %s@%s, which is not a version from the npm registry; git, file, URL and other dependency sources are not supported", name, version, dep, spec)
}

func DependencyName(name, dep string) error {
	return fmt.Errorf("%s depends on a package with an invalid name: %q", name, dep)
}

func DependencyRange(name, version, dep string, err error) error {
	return fmt.Errorf("%s@%s depends on %s with a version range that cannot be read: %w", name, version, dep, err)
}

func VersionConflict(dep string, requirements []string) error {
	return fmt.Errorf("version conflict for %s (%s): Pierrot installs a single version of each package, so these requirements have to agree on one", dep, strings.Join(requirements, "; "))
}

func VersionRange(spec string, err error) error {
	return fmt.Errorf("invalid version range %q: %w", spec, err)
}

func EmptyRange() error {
	return stderrors.New("the range has no version in it")
}

func InvalidVersion(version string) error {
	return fmt.Errorf("%q is not a valid version (expected up to three numbers like 1.2.3, where x or * stands for any number)", version)
}

func RangeOperator(op string) error {
	return fmt.Errorf("the range operator %q is not supported (use =, <, <=, >, >=, ~ or ^)", op)
}

func Tarball(err error) error {
	return fmt.Errorf("the package tarball is not a valid .tgz file: %w", err)
}

func TarEntryType(name string) error {
	return fmt.Errorf("the package contains %q, which is a link or a special file; only regular files and folders are allowed", name)
}

func TarEntryPath(name string) error {
	return fmt.Errorf("the package contains a suspicious path, %q: absolute paths, .. and : are not allowed, and nothing may land outside the package folder", name)
}

func PackageTooLarge(maxFiles int, maxFile, maxTotal int64) error {
	return fmt.Errorf("the package is too large: Pierrot accepts at most %d files, %s per file and %s in total", maxFiles, size(maxFile), size(maxTotal))
}

func PackageFileTooLarge(name string, limit int64) error {
	return fmt.Errorf("the file %q in the package is larger than %s", name, size(limit))
}
