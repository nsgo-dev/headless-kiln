package clispatial

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// Unchecked is something kiln check did not look at and the flag that makes it.
type Unchecked struct {
	What string `json:"what"`
	Flag string `json:"flag"`
}

// CheckCoverage is what kiln check looked at on a model and what a game asset needs that it did not, so a pass is not taken for more than it is. It is empty for a scene, whose checks SceneChecks lists.
type CheckCoverage struct {
	Checked    []string    `json:"checked,omitempty"`
	NotChecked []Unchecked `json:"notChecked,omitempty"`
}

// ModelCoverage returns what kiln check looks at on the model at path held to budget.
func ModelCoverage(path string, budget sceneprop.BudgetOptions) CheckCoverage {
	finished := clicore.IsStandaloneModelPath(path)
	c := CheckCoverage{Checked: []string{"the build", "z-fighting"}}
	if finished {
		c.Checked = []string{"loading", "zero-area triangles", "non-finite vertices", "z-fighting"}
	}
	preset := budget.Profile != ""
	for _, g := range []struct {
		on         bool
		what, flag string
	}{
		{budget.NoDegenerate, "zero-area triangles", "-no-degenerate"},
		{budget.RequireWholeWatertight || budget.RequireWatertight, "holes", "-require-whole-watertight"},
		{budget.NoNonManifold || preset, "non-manifold edges", "-no-nonmanifold"},
		{budget.RequireUV, "missing UVs", "-require-uv"},
		{budget.RequireUnitUV || preset, "UVs outside 0..1", "-require-unit-uv"},
		{budget.PBRRanges, "PBR values", "-pbr-ranges"},
		{budget.RequireGrounded, "ground contact", "-require-grounded"},
		{preset, "a platform's budget", "-budget"},
	} {
		switch {
		case slices.Contains(c.Checked, g.what):
		case g.on:
			c.Checked = append(c.Checked, g.what)
		default:
			c.NotChecked = append(c.NotChecked, Unchecked{What: g.what, Flag: g.flag})
		}
	}
	return c
}

// SceneChecks lists what kiln check looks at on a 3D scene held to budget, over a cutscene when animated is set.
func SceneChecks(animated, coplanar bool, budget sceneprop.BudgetOptions) []string {
	c := []string{"loading", "view", "light", "whether anything floats, is sunk, stands in a wall or cuts into another thing"}
	if animated {
		c = append(c, "the animation")
	}
	if coplanar {
		c = append(c, "z-fighting")
	}
	if budget.Active() {
		c = append(c, "the budget")
	}
	return c
}

// WriteCoverage writes the last line of a kiln check that passed with the findings ds: that it is ok, what each distinct coverage checked and what it did not. It writes nothing when no coverage says anything.
func WriteCoverage(w io.Writer, ds []diag.Diagnostic, coverages ...CheckCoverage) {
	warnings := 0
	for _, d := range ds {
		if d.Severity == diag.Warning {
			warnings++
		}
	}
	ok := "ok"
	switch {
	case warnings == 1:
		ok = "ok, 1 warning"
	case warnings > 1:
		ok = fmt.Sprintf("ok, %d warnings", warnings)
	}
	var written []string
	for _, c := range coverages {
		if len(c.Checked) == 0 {
			continue
		}
		line := ok + "; checked: " + strings.Join(c.Checked, ", ")
		var not []string
		for _, u := range c.NotChecked {
			not = append(not, u.What+" ("+u.Flag+")")
		}
		if len(not) > 0 {
			line += "; not checked: " + strings.Join(not, ", ")
		}
		if !slices.Contains(written, line) {
			written = append(written, line)
			fmt.Fprintln(w, line)
		}
	}
}
