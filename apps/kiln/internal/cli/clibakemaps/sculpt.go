package clibakemaps

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// parseSculptView reads a sculpt -view: a viewpoint preset, side naming the right view, or az,el in degrees for the studio camera's orbit.
func ParseSculptView(s string) (preset string, az, el float32, err error) {
	if !strings.Contains(s, ",") {
		if s == "side" {
			return scenecore4.ViewRight, 0, 0, nil
		}
		if !scenecore6.ValidView(s) {
			return "", 0, 0, clicore.Usagef("-view must be front, back, right, side, left, top, bottom, iso, isometric, dimetric or az,el in degrees, got %q", s)
		}
		return s, 0, 0, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return "", 0, 0, clicore.Usagef("-view expects a preset or az,el in degrees, got %q", s)
	}
	a, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	e, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if e1 != nil || e2 != nil || math.IsNaN(a) || math.IsInf(a, 0) || math.IsNaN(e) || math.IsInf(e, 0) {
		return "", 0, 0, clicore.Usagef("-view angles must be finite numbers, got %q", s)
	}
	if e < -89 || e > 89 {
		return "", 0, 0, clicore.Usagef("-view elevation must be between -89 and 89 degrees, got %v", e)
	}
	return "", float32(a), float32(e), nil
}

// sculptLegend is the <preview>.legend.json of a -preview-by preview.
type SculptLegend struct {
	By      string                          `json:"by"`
	View    string                          `json:"view,omitempty"`
	Preview string                          `json:"preview"`
	Width   int                             `json:"width"`
	Height  int                             `json:"height"`
	Owners  []scenesculpt.SculptLegendEntry `json:"owners"`
}

// majorityOwner is the owner of a triangle whose vertices idx have the owners ids: the one two vertices share, else the first vertex's, so the preview's colour boundaries follow triangle edges.
func MajorityOwner(ids []int32, idx [3]int) int32 {
	a, b, c := ids[idx[0]], ids[idx[1]], ids[idx[2]]
	if b == c && a != b {
		return b
	}
	return a
}

// placeLegend sets each legend entry's screen centroid: the mean position, in pixels of the sz preview through cam, of the vertices it owns that lie in front of the camera, rounded to a tenth of a pixel.
func PlaceLegend(sc *sceneclothedit1.Scene, cam *scene3d.Camera, sz clicore.Size, ids [][]int32, legend []scenesculpt.SculptLegendEntry) {
	type acc struct {
		x, y float64
		n    int
	}
	sums := map[int32]*acc{}
	vp := cam.ViewProj()
	d := sc.Built.Drawables[0]
	wm := d.Node.WorldMatrix()
	for p := range d.Parts {
		for v, pos := range d.Parts[p].Mesh.Positions {
			c := vp.MulVec4(wm.TransformPoint(pos).Vec4(1))
			if c.W <= 1e-6 {
				continue
			}
			a := sums[ids[p][v]]
			if a == nil {
				a = &acc{}
				sums[ids[p][v]] = a
			}
			a.x += (float64(c.X/c.W) + 1) * 0.5 * float64(sz.W)
			a.y += (1 - float64(c.Y/c.W)) * 0.5 * float64(sz.H)
			a.n++
		}
	}
	for k := range legend {
		if a := sums[int32(legend[k].ID)]; a != nil && a.n > 0 {
			legend[k].ScreenCentroid = [2]float64{math.Round(a.x/float64(a.n)*10) / 10, math.Round(a.y/float64(a.n)*10) / 10}
		}
	}
}

// sculptMaterialNames names the materials of a sculpt PaintSculpt split into one part per material after the sculpt's materials, or is nil when it did not split it.
func SculptMaterialNames(sc *sceneclothedit1.Scene, paint scenesculpt.SculptPaint) map[uint32]string {
	if paint.GLBMaterialNames == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != len(paint.Materials) {
		return nil
	}
	names := map[uint32]string{}
	for i, p := range sc.Built.Drawables[0].Parts {
		names[p.MaterialID] = paint.Materials[i].Name
	}
	return names
}

// sculptFormatDrops warns, with export-attribute-dropped, about the blended vertex colours, the several materials, the baked occlusion and ORM settings and the skin a sculpt has that a format other than .glb cannot carry.
func SculptFormatDrops(sc *sceneclothedit1.Scene, field *sceneclothedit2.SculptField, format string, paint scenesculpt.SculptPaint) []diag.Diagnostic {
	var out []diag.Diagnostic
	add := func(object, what string) {
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			Object:   object,
			Message:  fmt.Sprintf("%s: the %s output drops %s", object, format, what),
			Fix:      "write .glb to keep the sculpt's colours, materials, baked maps and bones",
		})
	}
	for _, dr := range sceneexportmesh.MeshFormatDrops(sc.Built, format, "") {
		// The sculpt's materials are reported below by the names it gives them.
		if !dr.Info {
			add(dr.Object, dr.What)
		}
	}
	if len(paint.Materials) > 1 && (!sceneexportmesh.FormatKeepsMaterials(format) || SculptMaterialNames(sc, paint) == nil) {
		names := make([]string, len(paint.Materials))
		for i, m := range paint.Materials {
			names[i] = m.Name
		}
		add(sc.Built.Drawables[0].Object, "the materials "+strings.Join(names, ", ")+"; the surface is written as one mesh")
	}
	var pbrMaps []string
	if field != nil && !sceneexportmesh.FormatKeepsORMMaps(format) && field.HasAOSettings() {
		pbrMaps = append(pbrMaps, "ambient occlusion")
	}
	if field != nil && !sceneexportmesh.FormatKeepsORMMaps(format) && field.HasORMSettings() {
		pbrMaps = append(pbrMaps, "metallic-roughness (ORM)")
	}
	if len(pbrMaps) > 0 {
		add(sc.Built.Drawables[0].Object, "the baked "+strings.Join(pbrMaps, " and ")+" map settings")
	}
	return out
}
