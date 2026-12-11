// Package assets finds and downloads free 3D models, PBR materials and HDRIs from public libraries into a project folder, with a kiln-asset.yaml sidecar recording where each file came from, under which licence, and its SHA-256.
package assets

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Type is the kind of asset.
type Type string

// The asset types every source maps its own categories onto.
const (
	Model    Type = "model"
	Material Type = "material"
	HDRI     Type = "hdri"
)

// ParseType parses a -type value; "" is any type.
func ParseType(s string) (Type, error) {
	switch t := Type(strings.ToLower(strings.TrimSpace(s))); t {
	case "", Model, Material, HDRI:
		return t, nil
	}
	return "", fmt.Errorf("type must be model, material or hdri, got %q", s)
}

// Asset is one search result, or the metadata of the asset get downloads.
type Asset struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   Type   `json:"type"`
	// License is an SPDX identifier, or a LicenseRef- for licences outside SPDX.
	License   string `json:"license"`
	Author    string `json:"author,omitempty"`
	Polycount int    `json:"polycount,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Page      string `json:"page"`
	// Attribution is the credit line to publish with the asset, also where the licence does not require one.
	Attribution string `json:"attribution"`
	// rank orders results within one source: higher first.
	rank int
	// extra is source data Files needs, such as a download path found while searching.
	extra string
	// thumbAuth is the credential the preview image needs, if any.
	thumbAuth *Auth
}

// Ref is the source:id form get and thumb take.
func (a *Asset) Ref() string { return a.Source + ":" + a.ID }

// Query is a search.
type Query struct {
	Words []string
	Type  Type
	// Licenses, when set, keeps only these licence families (see Family); otherwise every reusable licence is kept.
	Licenses []string
	// Restricted keeps NonCommercial and NoDerivatives licences, which kiln leaves out unless asked.
	Restricted bool
	Limit      int
}

// Request is what get downloads of one asset.
type Request struct {
	Res    string // 1k, 2k or 4k
	Format string // glb or gltf
}

// Auth is a credential added to one request, never to its URL as written anywhere.
type Auth struct {
	Header map[string]string
	Query  map[string]string
}

// Remote is one file of an asset to download.
type Remote struct {
	// Path is where the file lands, slash-separated and relative to the asset directory; unused for an archive.
	Path string
	URL  string
	// Size and MD5 are what the source states, checked when known.
	Size int64
	MD5  string
	// Archive marks a zip whose entries are extracted into the asset directory.
	Archive bool
	Auth    *Auth
}

// KeySpec describes the API key a source needs.
type KeySpec struct {
	// Env is the environment variable that holds the key.
	Env string
	// Page is the official page where a user creates the key.
	Page string
	// Adds says what the key unlocks.
	Adds string
	// SearchFree is set when search works without the key and only downloads need it.
	SearchFree bool
}

// About describes a source for kiln assets sources.
type About struct {
	Name     string
	Title    string
	Types    []Type
	Licenses string
	Terms    string
	Key      *KeySpec
}

// Source is one asset library.
type Source interface {
	About() About
	// Search returns matches for q, best first; it may return more than q.Limit.
	Search(ctx context.Context, c *Client, q Query) ([]Asset, error)
	// Info returns the metadata of one asset.
	Info(ctx context.Context, c *Client, id string) (*Asset, error)
	// Files returns what to download for a, as Info returned it.
	Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error)
}

// KeyChecker is a source that can test a key with one cheap authenticated request.
type KeyChecker interface {
	CheckKey(ctx context.Context, c *Client, key string) error
}

// Preparer is a source whose downloads need rearranging before use; Prepare returns the files it added, relative to dir.
type Preparer interface {
	Prepare(dir string, files []string) ([]string, error)
}

// NeedsKeyError reports a source used without its key.
type NeedsKeyError struct{ Source string }

func (e *NeedsKeyError) Error() string {
	return fmt.Sprintf("%s needs an API key: run kiln assets key set %s", e.Source, e.Source)
}

// AsNeedsKey returns the NeedsKeyError in err, or nil.
func AsNeedsKey(err error) *NeedsKeyError {
	e, _ := errors.AsType[*NeedsKeyError](err)
	return e
}

// Sources returns every source in the order search lists them.
func Sources() []Source {
	return []Source{PolyHaven{}, AmbientCG{}, Sketchfab{}, PolyPizza{}, Smithsonian{}, NASA{}, Objaverse{}, Fuel{}}
}

// Name returns a source's name.
func Name(s Source) string { return s.About().Name }

// SourceNames is the -source values besides all.
func SourceNames() []string {
	var names []string
	for _, s := range Sources() {
		names = append(names, Name(s))
	}
	return names
}

// Lookup returns the source called name, or nil.
func Lookup(name string) Source {
	for _, s := range Sources() {
		if Name(s) == name {
			return s
		}
	}
	return nil
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.()/ -]{0,199}$`)

// ParseRef splits source:id and checks both, so an id can name a directory without escaping it.
func ParseRef(ref string) (Source, string, error) {
	name, id, ok := strings.Cut(ref, ":")
	if !ok {
		return nil, "", fmt.Errorf("want <source>:<id>, such as polyhaven:ArmChair_01, got %q", ref)
	}
	src := Lookup(strings.ToLower(name))
	if src == nil {
		return nil, "", fmt.Errorf("unknown source %q: want %s", name, strings.Join(SourceNames(), ", "))
	}
	if _, err := SafePath(id); err != nil || !idPattern.MatchString(id) || strings.Contains(id, "//") {
		return nil, "", fmt.Errorf("id %q may hold only letters, digits, spaces and _ . - ( ) /", id)
	}
	return src, id, nil
}

// DirName is the default directory name of an asset: assets/<DirName>.
func DirName(source, id string) string { return SafeName(source + "-" + id) }

// SafeName replaces every character of s but letters, digits, '-', '_' and '.' with '_', for file names made from ids.
func SafeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// Licences, as SPDX ids.
const (
	CC0          = "CC0-1.0"
	CCBY         = "CC-BY-4.0"
	CCBYSA       = "CC-BY-SA-4.0"
	CCBYND       = "CC-BY-ND-4.0"
	CCBYNC       = "CC-BY-NC-4.0"
	CCBYNCSA     = "CC-BY-NC-SA-4.0"
	CCBYNCND     = "CC-BY-NC-ND-4.0"
	PublicDomain = "LicenseRef-Public-Domain"
	// Generated is the licence of a file kiln gen made with a generative provider: no library licence applies, the provider's terms do, and NSGo Game credits record it as GeneratedLicenseRef.
	Generated           = "generated"
	GeneratedLicenseRef = "LicenseRef-Kiln-Generated"
)

// families are the licence families -license takes, reusable ones first.
var families = []string{"cc0", "public-domain", "cc-by", "cc-by-sa", "cc-by-nd", "cc-by-nc", "cc-by-nc-sa", "cc-by-nc-nd"}

// Family returns the -license family of an SPDX id, whatever its version, or "".
func Family(license string) string {
	switch {
	case license == PublicDomain:
		return "public-domain"
	case strings.HasPrefix(license, "CC0-"):
		return "cc0"
	case strings.HasPrefix(license, "CC-BY"):
		f := strings.ToLower(license)
		if i := strings.LastIndexByte(f, '-'); i > 0 && strings.ContainsAny(f[i+1:], "0123456789") {
			f = f[:i]
		}
		if slices.Contains(families, f) {
			return f
		}
	}
	return ""
}

// ParseLicenses parses a comma-separated -license value of families (cc0, cc-by, ...) or SPDX ids into families.
func ParseLicenses(s string) ([]string, error) {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		f := strings.ToLower(p)
		if !slices.Contains(families, f) {
			f = Family(strings.ToUpper(p))
		}
		if f == "" {
			return nil, fmt.Errorf("unknown licence %q: want %s", part, strings.Join(families, ", "))
		}
		out = append(out, f)
	}
	return out, nil
}

// Reusable reports whether a licence allows reuse in any project, including commercial work and modified copies: public domain, CC0, CC-BY, CC-BY-SA and generated files, which the provider's terms cover.
func Reusable(license string) bool {
	if license == Generated || license == GeneratedLicenseRef {
		return true
	}
	switch Family(license) {
	case "cc0", "public-domain", "cc-by", "cc-by-sa":
		return true
	}
	return false
}

// Restricted reports whether license is a Creative Commons licence with NonCommercial or NoDerivatives terms.
func Restricted(license string) bool { return RestrictedFamily(Family(license)) }

// RestrictedFamily reports whether a licence family has NonCommercial or NoDerivatives terms.
func RestrictedFamily(family string) bool {
	switch family {
	case "cc-by-nd", "cc-by-nc", "cc-by-nc-sa", "cc-by-nc-nd":
		return true
	}
	return false
}

// Allowed reports whether q keeps an asset under license: a listed family, or without a list any reusable one, and restricted ones only when asked. Licences outside these families are never kept.
func (q *Query) Allowed(license string) bool {
	if len(q.Licenses) > 0 {
		return slices.Contains(q.Licenses, Family(license))
	}
	return Reusable(license) || q.Restricted && Restricted(license)
}

// Permitted reports whether get may download an asset under license.
func Permitted(license string, restricted bool) bool {
	return Reusable(license) || restricted && Restricted(license)
}

var ccURL = regexp.MustCompile(`creativecommons\.org/(licenses|publicdomain)/([a-z-]+)/(\d\.\d)`)

// licenseFromURL returns the SPDX id of a Creative Commons deed URL, or "".
func licenseFromURL(u string) string {
	m := ccURL.FindStringSubmatch(strings.ToLower(u))
	switch {
	case m == nil:
		return ""
	case m[1] == "publicdomain" && m[2] == "zero":
		return "CC0-" + m[3]
	case m[1] == "licenses":
		return "CC-" + strings.ToUpper(m[2]) + "-" + m[3]
	}
	return ""
}

// licenseURL is the deed of each Creative Commons licence.
func licenseURL(license string) string {
	if v, ok := strings.CutPrefix(license, "CC0-"); ok {
		return "https://creativecommons.org/publicdomain/zero/" + v + "/"
	}
	if s, ok := strings.CutPrefix(license, "CC-"); ok {
		if i := strings.LastIndexByte(s, '-'); i > 0 {
			return "https://creativecommons.org/licenses/" + strings.ToLower(s[:i]) + "/" + s[i+1:] + "/"
		}
	}
	return ""
}

// attribution is the TASL credit line (title, author, source, licence) Creative Commons recommends.
func attribution(title, page, author, publisher, license string) string {
	credit := fmt.Sprintf("%q", title)
	if author != "" {
		credit += " by " + author
	}
	if publisher != "" && publisher != author {
		credit += ", " + publisher
	}
	credit += " (" + page + ")"
	if u := licenseURL(license); u != "" {
		return credit + ", " + license + " (" + u + ")"
	}
	if license == PublicDomain {
		return credit + ", public domain"
	}
	return credit + ", " + license
}

// matches reports whether every word appears in one of fields, ignoring case.
func matches(words []string, fields ...string) bool {
	hay := strings.ToLower(strings.Join(fields, " "))
	for _, w := range words {
		if !strings.Contains(hay, strings.ToLower(w)) {
			return false
		}
	}
	return true
}

// nameScore counts the words that appear in name, which ranks results across sources.
func nameScore(words []string, name string) int {
	n := 0
	for _, w := range words {
		if matches([]string{w}, name) {
			n++
		}
	}
	return n
}

// SafePath turns a slash-separated relative path from a source or an archive into a local path that stays inside the asset directory, or fails.
func SafePath(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || path.IsAbs(name) {
		return "", fmt.Errorf("unsafe path %q", name)
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("unsafe path %q", name)
	}
	local := filepath.FromSlash(clean)
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("unsafe path %q", name)
	}
	return local, nil
}
