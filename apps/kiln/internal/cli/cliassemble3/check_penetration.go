package cliassemble3

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
)

// penetrationCheck is kiln check -anim-penetration and -margin.
type penetrationCheck struct {
	on     bool
	margin float64
}

func (p *penetrationCheck) Define(fs *flag.FlagSet) {
	fs.BoolVar(&p.on, "anim-penetration", false, fmt.Sprintf("on a rigged .glb, sample every clip at %d fps and warn where a forearm, hand or shin comes within -margin of capsules fitted around the rest skin of the hips, spine, chest, neck, head and thighs", animconstraints.PenetrationFPS))
	fs.Float64Var(&p.margin, "margin", animconstraints.DefaultPenetrationMargin, "with -anim-penetration, the clearance in `metres` a limb keeps from the body")
}

// penetrationRun is what -anim-penetration found in one file.
type penetrationRun struct {
	ds  []diag.Diagnostic
	rep *animconstraints.PenetrationReport
}

// run sweeps the clips of the rig at path, nil without -anim-penetration.
func (p *penetrationCheck) Run(fs *flag.FlagSet, path string) (*penetrationRun, error) {
	if !p.on {
		if clicore.FlagSet(fs, "margin") {
			return nil, clicore.Usagef("-margin needs -anim-penetration")
		}
		return nil, nil
	}
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		return nil, clicore.Usagef("-anim-penetration checks the clips of a rigged .glb, and %s is not one", path)
	}
	if !(p.margin >= 0) || math.IsInf(p.margin, 0) {
		return nil, clicore.Usagef("-margin must be finite and nonnegative, got %g", p.margin)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := modelfile.Load(data, nil)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	rep, err := animconstraints.ClipPenetration(doc, animconstraints.PenetrationOptions{Margin: p.margin, FPS: animconstraints.PenetrationFPS})
	if err != nil {
		return nil, err
	}
	run := &penetrationRun{rep: &rep}
	for _, c := range rep.Clips {
		for _, h := range c.Hits {
			run.ds = append(run.ds, clispatial.PenetrationDiagnostic(path, c.Name, h, p.margin,
				fmt.Sprintf("move the limb out with kiln clip depenetrate %s -clips %s -margin %s -o <out.glb>", path, c.Name, clispatial.Num(p.margin))))
		}
	}
	return run, nil
}

// add puts the findings into doc; a nil run adds nothing.
func (r *penetrationRun) Add(doc *CheckResult) {
	if r == nil {
		return
	}
	doc.Diagnostics = append(doc.Diagnostics, r.ds...)
	doc.AnimPenetration = r.rep
	diag.Sort(doc.Diagnostics)
}
