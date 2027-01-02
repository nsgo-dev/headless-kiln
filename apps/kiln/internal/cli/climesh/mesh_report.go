package climesh

import (
	"context"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const CleanupUsage = "comma-separated cleanup `passes` run before the other modifiers, for the debris image-to-3D generators leave: duplicates (degenerate and repeated triangles), islands (shells smaller than -min-island), enclosed (shells wholly inside another closed shell) and hidden (triangles no ray from outside reaches at rest, such as those inside where a generated surface runs into itself; it opens the surface there, which a pose may reveal and which holds decimation and kiln rig back, so it is best left for a model that is not decimated further); they only drop triangles, so they run on skinned parts and parts with morph targets"

// parseCleanupFlag reads -cleanup.
func ParseCleanupFlag(s string) (scenemesh.CleanupOptions, error) {
	var o scenemesh.CleanupOptions
	for _, raw := range strings.Split(s, ",") {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "":
		case "duplicates":
			o.Duplicates = true
		case "islands":
			o.Islands = true
		case "enclosed":
			o.Enclosed = true
		case "hidden":
			o.Hidden = true
		default:
			return o, clicore.Usagef("-cleanup pass %q must be duplicates, islands, enclosed or hidden", strings.TrimSpace(raw))
		}
	}
	return o, nil
}

// lodTarget is one level of -lods: a share of the base model's triangles, or with Tris above 0 a triangle count for the whole model.
type LodTarget struct {
	Ratio float64
	Tris  int
}

// parseLODTargets reads the -lods of kiln mesh: each level a ratio in (0, 1] or a whole triangle count above 1, finest first, each coarser than the one before among its own kind. resolveLODTargets checks the order across kinds once the base model's count is known.
func ParseLODTargets(s string) ([]LodTarget, error) {
	var out []LodTarget
	lastRatio, lastTris := math.Inf(1), math.MaxInt
	for _, raw := range strings.Split(s, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		if n, err := strconv.Atoi(tok); err == nil && n > 1 {
			if n >= lastTris {
				return nil, clicore.Usagef("-lods levels must decrease from the finest to the coarsest, got %d triangles after %d", n, lastTris)
			}
			lastTris = n
			out = append(out, LodTarget{Tris: n})
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			return nil, clicore.Usagef("-lods level %q must be a ratio in (0, 1] or a whole triangle count above 1", tok)
		}
		if v >= lastRatio {
			return nil, clicore.Usagef("-lods ratios must decrease from the finest level to the coarsest, got %g after %g", v, lastRatio)
		}
		lastRatio = v
		out = append(out, LodTarget{Ratio: v})
	}
	if len(out) == 0 {
		return nil, clicore.Usagef("-lods must list at least one level")
	}
	return out, nil
}

// resolveLODTargets turns each level into its ratio of base, the triangle count of the model the levels are decimated from, a count at or above base becoming 1. The ratios must decrease.
func ResolveLODTargets(levels []LodTarget, base int) ([]float64, error) {
	out := make([]float64, len(levels))
	for i, l := range levels {
		r := l.Ratio
		if l.Tris > 0 {
			r = 1
			if base > 0 && l.Tris < base {
				r = float64(l.Tris) / float64(base)
			}
		}
		if i > 0 && r >= out[i-1] {
			return nil, clicore.Usagef("-lods level %d (%s) keeps no fewer of the model's %d triangles than the level before it", i, l, base)
		}
		out[i] = r
	}
	return out, nil
}

func (l LodTarget) String() string {
	if l.Tris > 0 {
		return strconv.Itoa(l.Tris) + " triangles"
	}
	return strconv.FormatFloat(l.Ratio, 'g', -1, 64)
}

// Tile size and views of the -report sheet.
const (
	ReportTileW = 320
	ReportTileH = 480
)

// meshReport renders the rows of kiln mesh -report: the source and each level, from the front, from the side and at the face, all framed on the source so the rows line up.
type meshReport struct {
	body, face math3d.AABB
	hasFace    bool
	rows       map[int][]*image.RGBA
	labels     map[int]string
}

// newMeshReport frames the report on b, the source before any decimation.
func newMeshReport(b *scenemodel.Built) (*meshReport, error) {
	body, ok := scenemesh.RestWorldBounds(b)
	if !ok {
		return nil, fmt.Errorf("-report: the model has no visible geometry")
	}
	r := &meshReport{body: body, rows: map[int][]*image.RGBA{}, labels: map[int]string{}}
	r.face, r.hasFace = scenemesh.TopBounds(b, 1.0/7)
	return r, nil
}

// add renders b as row, labelled label; row -1 is the source.
func (r *meshReport) Add(b *scenemodel.Built, row int, label string) error {
	aspect := float32(ReportTileW) / ReportTileH
	type shot struct {
		box  math3d.AABB
		view string
	}
	views := []shot{{r.body, scenecore4.ViewFront}, {r.body, scenecore4.ViewRight}}
	if r.hasFace {
		views = append(views, shot{r.face, scenecore4.ViewFront})
	}
	var tiles []*image.RGBA
	for _, v := range views {
		cam, err := scenecore7.ViewCamera(v.box, v.view, aspect)
		if err != nil {
			return err
		}
		img, _, err := renderanime.FastPreview(b, cam, renderlookdev.FastPreviewOptions{W: ReportTileW, H: ReportTileH, Shading: rendercore.ShadingClay})
		if err != nil {
			return fmt.Errorf("-report: %w", err)
		}
		tiles = append(tiles, img)
	}
	r.rows[row], r.labels[row] = tiles, label
	return nil
}

// write lays the rows out, the source first, and writes the sheet to path.
func (r *meshReport) InternalWrite(path string, levels int) error {
	var tiles []*image.RGBA
	var labels []string
	for row := -1; row < levels; row++ {
		ts, ok := r.rows[row]
		if !ok {
			continue
		}
		for i, t := range ts {
			tiles = append(tiles, t)
			if i == 0 {
				labels = append(labels, r.labels[row])
			} else {
				labels = append(labels, "")
			}
		}
	}
	cols := 2
	if r.hasFace {
		cols = 3
	}
	return WritePNGFile(path, mediacore.LabeledSheet(tiles, labels, cols))
}

// reportLabel is a row's label: its name, its triangle count and, for a level, its largest deviation from the source in millimetres.
func reportLabel(name string, tris int, dev *scenemesh.Deviation) string {
	s := fmt.Sprintf("%s %d TRI", name, tris)
	if dev != nil {
		s += fmt.Sprintf(" MAX %.1fMM", dev.Max*1000)
	}
	return s
}

// lodMeasure measures each level of kiln mesh -lods against the base model and renders it into the -report-out sheet. A nil *lodMeasure does nothing.
type LodMeasure struct {
	file      string
	freeSeams bool
	diags     []diag.Diagnostic
	src       *scenemesh.RestSurface
	targets   []LodTarget
	report    *meshReport
	path      string
	baseTris  int
	maxError  float64
}

// MissedTarget reports whether triangles is more than LodSlack past target, the triangles a decimation was asked for.
func MissedTarget(triangles, target int) bool {
	return target > 0 && float64(triangles) > float64(target)*(1+clicore.LodSlack)
}

// DecimationMissed warns that what, the model or a LOD level of file, kept more than LodSlack past the target triangles asked, or returns nil. QEM leaves every separate piece a few triangles and keeps the sharp turns of open borders, and cannot close a UV seam that ends inside a chart, so a model of many small pieces, or one whose charts are full of such cuts, stops well above a small budget; with freeSeams the seams no longer hold it. maxError is the -max-error bound, which can stop it as well.
func DecimationMissed(file, what string, triangles, target int, freeSeams bool, maxError float64) *diag.Diagnostic {
	if !MissedTarget(triangles, target) {
		return nil
	}
	msg := fmt.Sprintf("%s kept %d triangles of the %d asked: decimation leaves every separate piece at least 4 triangles, keeps the sharp turns of open borders and cannot close UV seams that end inside a chart", what, triangles, target)
	fix := fmt.Sprintf("merge or drop small pieces, pass -free-seams to decimate across the UV seams, try kiln meshdecimate -target-tris %d, which takes some models of hard-edged pieces further, or bake a level of its own with kiln bakemaps -target-tris %d, which unwraps the decimated mesh anew and bakes the textures onto it", target, target)
	if freeSeams {
		msg = fmt.Sprintf("%s kept %d triangles of the %d asked: decimation leaves every separate piece at least 4 triangles, keeps the sharp turns of open borders and weights protected regions", what, triangles, target)
		fix = fmt.Sprintf("merge or drop small pieces, close open borders, lower the -protect weights, try kiln meshdecimate -target-tris %d, which takes some models of hard-edged pieces further, or bake a level of its own with kiln bakemaps -target-tris %d", target, target)
	}
	if maxError > 0 {
		fix = fmt.Sprintf("raise -max-error %g if it is what stopped the decimation; else ", maxError) + fix
	}
	return &diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLODTargetMissed, Stage: diag.StageMesh, File: file, Message: msg, Fix: fix}
}

// FurDropped warns that the decimation r of file left none of its fur.
func FurDropped(file string, r *scenemesh.DecimationReport) *diag.Diagnostic {
	if r.Fur == nil || r.Fur.Shells > 0 {
		return nil
	}
	return &diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeMeshFurDropped, Stage: diag.StageMesh, File: file, Message: fmt.Sprintf("%d of %d triangles leave the fur fewer than %d of its %d shells, too few to look like fur, so the model is bare", r.TargetTriangles, r.SourceTriangles, furcoat.MinShells, r.Fur.SourceShells), Fix: "keep more triangles, or grow the fur anew on the decimated model with kiln fur -budget"}
}

// newLODMeasure captures b, the base model of baseTris triangles the levels decimate, and with reportPath renders its row of the sheet.
func NewLODMeasure(b *scenemodel.Built, file string, targets []LodTarget, reportPath string, baseTris int, freeSeams bool, maxError float64) (*LodMeasure, error) {
	// The distances are the surface's: fur loses shells on its way down, not shape.
	dress := furcoat.Undress(b)
	src := scenemesh.CaptureSurface(b)
	dress()
	m := &LodMeasure{file: file, freeSeams: freeSeams, baseTris: baseTris, maxError: maxError, src: src, targets: targets, path: reportPath}
	if reportPath == "" {
		return m, nil
	}
	var err error
	if m.report, err = newMeshReport(b); err != nil {
		return nil, err
	}
	return m, m.report.Add(b, -1, reportLabel("SOURCE", baseTris, nil))
}

// level records the target and deviation of lv, the level b now holds, and renders its row.
func (m *LodMeasure) Level(b *scenemodel.Built, lv *clicore.LodLevelResult) error {
	if m == nil {
		return nil
	}
	if lv.Level < len(m.targets) {
		lv.Target = m.targets[lv.Level].Tris
	}
	target := lv.Target
	if target == 0 {
		// Face decals keep every triangle at every level, so the ratio is of the rest.
		target = lv.KeptTriangles + int(math.Round(lv.Ratio*float64(m.baseTris-lv.KeptTriangles)))
	}
	if m.baseTris > 0 {
		lv.RatioReached = scenelod.RoundTo(float64(lv.Triangles)/float64(m.baseTris), 4)
	}
	if d := DecimationMissed(m.file, fmt.Sprintf("lod%d", lv.Level), lv.Triangles, target, m.freeSeams || lv.FreeSeams, m.maxError); d != nil {
		m.diags = append(m.diags, *d)
	}
	if lv.Ratio < 1 {
		m.src.Seen = nil
		if lv.Shells != nil {
			m.src.Seen = lv.Shells.Seen
		}
		dress := furcoat.Undress(b)
		dev := roundDeviation(m.src.Deviation(b, math3d.Mat4Identity()))
		dress()
		lv.Deviation = &dev
	}
	if m.report == nil {
		return nil
	}
	return m.report.Add(b, lv.Level, reportLabel(fmt.Sprintf("LOD%d", lv.Level), lv.Triangles, lv.Deviation))
}

// diagnostics returns the warnings of the levels measured so far.
func (m *LodMeasure) Diagnostics() []diag.Diagnostic {
	if m == nil {
		return nil
	}
	return m.diags
}

// write writes the sheet of levels rows, returning its path, or "" without -report.
func (m *LodMeasure) InternalWrite(levels int) (string, error) {
	if m == nil || m.report == nil {
		return "", nil
	}
	return m.path, m.report.InternalWrite(m.path, levels)
}

// ShellText is the text report of the separate shells a level leaves out.
func ShellText(r *scenelod.ShellReport) string {
	var out []string
	if r != nil && r.Hidden > 0 {
		out = append(out, fmt.Sprintf("%d hidden", r.Hidden))
	}
	if r != nil && r.Dropped > 0 {
		out = append(out, fmt.Sprintf("%d tiny", r.Dropped))
	}
	if len(out) == 0 {
		return ""
	}
	return ", left out " + strings.Join(out, " and ") + " shells"
}

// roundDeviation rounds d to tenths of a millimetre and hundredths of a percent, as the JSON reports it.
func roundDeviation(d scenemesh.Deviation) scenemesh.Deviation {
	r := func(v, perUnit float64) float64 { return math.Round(v*perUnit) / perUnit }
	return scenemesh.Deviation{Max: r(d.Max, 1e5), Mean: r(d.Mean, 1e5), MaxPercent: r(d.MaxPercent, 100)}
}

// decimateMeasured runs opts on b as ApplyMeshModifiersProtected does, and when opts decimates, measures the decimation into doc.Deviation and with reportPath writes the -report sheet: the modifiers before decimation run first, so the measurement and the sheet's source row see the model decimation starts from.
func DecimateMeasured(b *scenemodel.Built, opts scenemesh.MeshProcessOptions, protect []scenemesh.ProtectRegion, reportPath string, doc *MeshResult) (scenemesh.MeshProcessReport, error) {
	if opts.TargetTriangles == 0 && (opts.DecimateRatio <= 0 || opts.DecimateRatio >= 1) {
		return scenemeshops.ApplyMeshModifiersProtected(context.Background(), b, opts, protect)
	}
	pre, rest := opts.SplitAtDecimation()
	preRep, err := scenemeshops.ApplyMeshModifiers(b, pre)
	if err != nil {
		return preRep, err
	}
	// The distances are the surface's, as NewLODMeasure's are.
	dress := furcoat.Undress(b)
	src := scenemesh.CaptureSurface(b)
	dress()
	var rpt *meshReport
	if reportPath != "" {
		if rpt, err = newMeshReport(b); err != nil {
			return preRep, err
		}
		if err := rpt.Add(b, -1, reportLabel("SOURCE", preRep.AfterTriangles, nil)); err != nil {
			return preRep, err
		}
	}
	rep, err := scenemeshops.ApplyMeshModifiersProtected(context.Background(), b, rest, protect)
	if err != nil {
		return rep, err
	}
	rep.BeforeTriangles, rep.BeforeVertices = preRep.BeforeTriangles, preRep.BeforeVertices
	rep.Repair, rep.Cleanup = preRep.Repair, preRep.Cleanup
	if d := rep.Decimation; d != nil && d.Shells != nil {
		src.Seen = d.Shells.Seen
	}
	dress = furcoat.Undress(b)
	dev := roundDeviation(src.Deviation(b, rep.Transform))
	dress()
	doc.Deviation = &dev
	if rpt == nil {
		return rep, nil
	}
	// -center, -ground and -normalize-size moved the result: frame it where they took the source.
	rpt.body, rpt.face = transformBox(rpt.body, rep.Transform), transformBox(rpt.face, rep.Transform)
	if err := rpt.Add(b, 0, reportLabel("RESULT", rep.AfterTriangles, &dev)); err != nil {
		return rep, err
	}
	doc.Report = reportPath
	return rep, rpt.InternalWrite(reportPath, 1)
}

// transformBox returns the bounds of box's corners under m.
func transformBox(box math3d.AABB, m math3d.Mat4) math3d.AABB {
	if m == math3d.Mat4Identity() {
		return box
	}
	out := math3d.AABB{Min: math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}, Max: math3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}}
	for c := range 8 {
		p := box.Min
		if c&1 != 0 {
			p.X = box.Max.X
		}
		if c&2 != 0 {
			p.Y = box.Max.Y
		}
		if c&4 != 0 {
			p.Z = box.Max.Z
		}
		q := m.TransformPoint(p)
		out.Min = math3d.Vec3{X: min(out.Min.X, q.X), Y: min(out.Min.Y, q.Y), Z: min(out.Min.Z, q.Z)}
		out.Max = math3d.Vec3{X: max(out.Max.X, q.X), Y: max(out.Max.Y, q.Y), Z: max(out.Max.Z, q.Z)}
	}
	return out
}
