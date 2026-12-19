package assets

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
)

// Credit returns the credit NSGo Game's import sidecar records for the asset: its author (the library when the asset names none), SPDX licence, page and attribution line. It fails when the licence is not an SPDX expression, which game release would refuse.
func (sc *Sidecar) Credit() (importsettings.Credit, error) {
	c := importsettings.Credit{
		Author:  oneLine(sc.Author),
		License: oneLine(sc.License),
		Source:  oneLine(sc.Page),
		Notice:  strings.TrimSpace(sc.Attribution),
	}
	if c.Author == "" {
		c.Author = sc.Source
	}
	if c.License == Generated {
		c.License = GeneratedLicenseRef
	}
	if err := importsettings.ValidateLicense(c.License); err != nil {
		return c, fmt.Errorf("%s:%s has no SPDX licence to credit: %w", sc.Source, sc.ID, err)
	}
	return c, nil
}

// WriteCredits writes the credit section into the import sidecar (<file>.import.yaml) of every file of the asset in dir, kiln-asset.yaml included, so go tool game release and game credits find who made it and under what licence however the game lists the folder. A file whose sidecar already holds a credit keeps it. It returns the sidecars' paths.
func (sc *Sidecar) WriteCredits(dir string) ([]string, error) {
	c, err := sc.Credit()
	if err != nil {
		return nil, err
	}
	files := []string{SidecarName}
	for _, f := range sc.Files {
		if !importsettings.IsSidecar(f.Path) {
			files = append(files, f.Path)
		}
	}
	var out []string
	for _, f := range files {
		p, err := importsidecar.Update(filepath.Join(dir, filepath.FromSlash(f)), func(s *importsettings.File) {
			if s.Credit == nil {
				s.Credit = &c
			}
		})
		if err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

// oneLine joins the words of s with single spaces, as a one-line credit field must be.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
