package gen

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
)

// ProvenanceSuffix is appended to a generated file's name for its provenance sidecar.
const ProvenanceSuffix = ".gen.yaml"

// Provenance is <file>.gen.yaml: how a generated file was made, so it can be traced, credited and checked. It never holds a key, an image's bytes or a signed link's query.
type Provenance struct {
	License   string `yaml:"license"`
	Provider  string `yaml:"provider"`
	Model     string `yaml:"model"`
	Endpoint  string `yaml:"endpoint"`
	Operation string `yaml:"operation"`
	Prompt    string `yaml:"prompt,omitempty"`
	// RevisedPrompt is the prompt the provider says it used, when it rewrote it.
	RevisedPrompt string            `yaml:"revisedPrompt,omitempty"`
	Params        map[string]string `yaml:"params,omitempty"`
	Inputs        []ProvenanceInput `yaml:"inputs,omitempty"`
	RequestID     string            `yaml:"requestId,omitempty"`
	JobID         string            `yaml:"jobId,omitempty"`
	// Cost is what the provider says the result cost, when it says.
	Cost string `yaml:"cost,omitempty"`
	// RequestKey is the cache key of the request: equal keys mean the same request.
	RequestKey string `yaml:"requestKey"`
	Generated  string `yaml:"generated"`
	Terms      string `yaml:"terms"`
	File       string `yaml:"file"`
	SHA256     string `yaml:"sha256"`
	Size       int64  `yaml:"size"`
}

// ProvenanceInput is one image a request sent: a local file by hash, or a public URL without its query.
type ProvenanceInput struct {
	Role   string `yaml:"role"`
	Name   string `yaml:"name,omitempty"`
	URL    string `yaml:"url,omitempty"`
	SHA256 string `yaml:"sha256,omitempty"`
}

// WriteOutput writes data to path atomically, then its provenance sidecar and an NSGo Game import sidecar crediting the provider, so go tool game release accepts the file. It returns the provenance sidecar's path.
func WriteOutput(path string, data []byte, p Provenance) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := writeOutput(path, data); err != nil {
		return "", err
	}
	p.License = assets.Generated
	p.File = filepath.Base(path)
	p.SHA256 = SHA256Hex(data)
	p.Size = int64(len(data))
	var b strings.Builder
	b.WriteString("# Written by kiln gen: how ")
	b.WriteString(p.File)
	b.WriteString(" was generated.\n")
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(p), enc.Close()); err != nil {
		return "", err
	}
	side := path + ProvenanceSuffix
	if err := writeOutput(side, []byte(b.String())); err != nil {
		return "", err
	}
	prov := LookupProvider(p.Provider)
	title := p.Provider
	if prov != nil {
		title = prov.Title
	}
	credit := importsettings.Credit{
		Author:  title + " " + p.Model,
		License: assets.GeneratedLicenseRef,
		Source:  p.Terms,
		Notice:  fmt.Sprintf("Generated with %s %s through kiln gen; see %s.", title, p.Model, filepath.Base(side)),
	}
	for _, f := range []string{path, side} {
		if _, err := importsidecar.Update(f, func(s *importsettings.File) { s.Credit = &credit }); err != nil {
			return side, err
		}
	}
	return side, nil
}

// ReadProvenance reads path's provenance sidecar; nil without error when there is none.
func ReadProvenance(path string) (*Provenance, error) {
	data, err := os.ReadFile(path + ProvenanceSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p Provenance
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", path+ProvenanceSuffix, err)
	}
	return &p, nil
}

// Current reports whether path holds the output of the request keyed key, unchanged since kiln gen wrote it.
func Current(path, key string) bool {
	p, err := ReadProvenance(path)
	if err != nil || p == nil || p.RequestKey != key {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && SHA256Hex(data) == p.SHA256
}
