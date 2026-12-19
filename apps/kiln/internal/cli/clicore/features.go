package clicore

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
)

// modelUnits returns the units a file is authored in and the metres in one of them: a CAD file's declared units, else metres, the unit of scenes, sculpts, assemblies and imported models.
func ModelUnits(path string) (string, float64, error) {
	if !IsCADFile(path) {
		return "m", 1, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	doc, _ := cadcore.Parse(path, raw)
	if doc == nil {
		return "m", 1, nil
	}
	name, s := cadcore.CanonicalUnits(doc.Units)
	return name, s, nil
}

// featureInputs returns every visible object's world-space triangles in units of metresPerUnit metres.
func FeatureInputs(sc *sceneclothedit1.Scene, metresPerUnit float64) []features.Input {
	meshes := sceneclothedit3.WorldMeshes(sc)
	out := make([]features.Input, len(meshes))
	k := 1 / metresPerUnit
	for i, m := range meshes {
		tris := make([][3]cadcore.Vec3, len(m.Tris))
		for j, t := range m.Tris {
			for c := range 3 {
				v := m.Verts[t[c]]
				tris[j][c] = cadcore.Vec3{X: v[0] * k, Y: v[1] * k, Z: v[2] * k}
			}
		}
		out[i] = features.Input{Name: m.Object, Tris: tris}
	}
	return out
}

// featuresOf recognises the features of every visible object of sc in the file's units.
func FeaturesOf(sc *sceneclothedit1.Scene, units string, metresPerUnit float64) *features.Report {
	rep := features.Analyze(units, FeatureInputs(sc, metresPerUnit))
	return &rep
}

// writeFeaturesSummary writes one line per part of a features report.
func WriteFeaturesSummary(w io.Writer, rep *features.Report) {
	if rep == nil {
		return
	}
	for _, p := range rep.Parts {
		bores, bosses := 0, 0
		for _, c := range p.Cylinders {
			if c.Kind == features.Bore {
				bores++
			} else {
				bosses++
			}
		}
		axes := make([]string, len(p.Symmetry))
		for i, s := range p.Symmetry {
			axes[i] = s.Axis
		}
		sym := "none"
		if len(axes) > 0 {
			sym = strings.Join(axes, ", ")
		}
		fmt.Fprintf(w, "features %s: size %g x %g x %g %s, genus %d, %d planes, %d bores, %d bosses, symmetric in %s\n",
			p.Name, p.Bounds.Size[0], p.Bounds.Size[1], p.Bounds.Size[2], rep.Units, p.Topology.Genus, len(p.Planes), bores, bosses, sym)
		for _, c := range p.Cylinders {
			end := ""
			if c.Through != nil {
				end = ", blind"
				if *c.Through {
					end = ", through"
				}
			}
			fmt.Fprintf(w, "  %s diameter %g, depth %g%s, axis %v at %v\n", c.Kind, c.Diameter, c.Depth, end, c.Axis, c.Center)
		}
	}
}
