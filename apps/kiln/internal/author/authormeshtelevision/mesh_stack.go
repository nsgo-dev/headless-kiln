package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// StackLayout selects how input GLB assets are arranged relative to each other.
type StackLayout string

const (
	// StackLayoutStackY stacks inputs vertically along +Y with exact bounding-box contact.
	StackLayoutStackY StackLayout = "stack-y"
	// StackLayoutRowX lines inputs up side-by-side along +X, grounded at y=0.
	StackLayoutRowX StackLayout = "row-x"
	// StackLayoutRowZ lines inputs up along +Z, grounded at y=0.
	StackLayoutRowZ StackLayout = "row-z"
	// StackLayoutGrid arranges inputs in an XZ catalog grid, grounded at y=0.
	StackLayoutGrid StackLayout = "grid"
	// StackLayoutCircle arranges inputs radially around the origin in the XZ plane, grounded at y=0.
	StackLayoutCircle StackLayout = "circle"
)

// ParseStackLayout parses a stack layout name. Empty defaults to stack-y.
func ParseStackLayout(s string) (StackLayout, error) {
	switch StackLayout(strings.ToLower(strings.TrimSpace(s))) {
	case "", StackLayoutStackY:
		return StackLayoutStackY, nil
	case StackLayoutRowX:
		return StackLayoutRowX, nil
	case StackLayoutRowZ:
		return StackLayoutRowZ, nil
	case StackLayoutGrid:
		return StackLayoutGrid, nil
	case StackLayoutCircle:
		return StackLayoutCircle, nil
	default:
		return "", fmt.Errorf("unknown layout %q (want stack-y, row-x, row-z, grid or circle)", s)
	}
}

// ListStackLayouts returns all supported stack layouts in canonical order.
func ListStackLayouts() []StackLayout {
	return []StackLayout{
		StackLayoutStackY,
		StackLayoutRowX,
		StackLayoutRowZ,
		StackLayoutGrid,
		StackLayoutCircle,
	}
}

// StackAlign selects cross-axis alignment for stack-y, row-x, row-z and grid cells.
type StackAlign string

const (
	// StackAlignCenter aligns items by their bounding-box center on cross axes.
	StackAlignCenter StackAlign = "center"
	// StackAlignMin aligns items by their bounding-box minimum on cross axes.
	StackAlignMin StackAlign = "min"
	// StackAlignMax aligns items by their bounding-box maximum on cross axes.
	StackAlignMax StackAlign = "max"
)

// ParseStackAlign parses a cross-axis alignment mode. Empty defaults to center.
func ParseStackAlign(s string) (StackAlign, error) {
	switch StackAlign(strings.ToLower(strings.TrimSpace(s))) {
	case "", StackAlignCenter:
		return StackAlignCenter, nil
	case StackAlignMin:
		return StackAlignMin, nil
	case StackAlignMax:
		return StackAlignMax, nil
	default:
		return "", fmt.Errorf("unknown align %q (want center, min or max)", s)
	}
}

// ListStackAligns returns all supported cross-axis alignment modes in canonical order.
func ListStackAligns() []StackAlign {
	return []StackAlign{
		StackAlignCenter,
		StackAlignMin,
		StackAlignMax,
	}
}

// StackOptions configures StackGLBs.
type StackOptions struct {
	Layout   StackLayout
	Align    StackAlign
	Gap      float64
	Cols     int
	Radius   float64
	Ground   bool
	CenterXZ bool
}

// DefaultStackOptions returns the default vertical stacking options.
func DefaultStackOptions() StackOptions {
	return StackOptions{
		Layout:   StackLayoutStackY,
		Align:    StackAlignCenter,
		Gap:      0,
		Cols:     0,
		Radius:   0,
		Ground:   true,
		CenterXZ: true,
	}
}

// StackPlacement describes the computed placement of one input GLB in the combined scene.
type StackPlacement struct {
	Input  string     `json:"input"`
	Name   string     `json:"name"`
	Offset [3]float64 `json:"offset"`
	Size   [3]float64 `json:"size"`
}

// StackReport summarizes geometry, material, bounds and per-input placement metrics.
type StackReport struct {
	Inputs         []string         `json:"inputs"`
	Output         string           `json:"output"`
	Layout         StackLayout      `json:"layout"`
	Count          int              `json:"count"`
	TotalVertices  int              `json:"totalVertices"`
	TotalTriangles int              `json:"totalTriangles"`
	TotalMaterials int              `json:"totalMaterials"`
	BoundsMin      [3]float64       `json:"boundsMin"`
	BoundsMax      [3]float64       `json:"boundsMax"`
	Placements     []StackPlacement `json:"placements"`
}

type mstkPartEntry struct {
	inputIdx  int
	origMatID uint32
	part      scenemodel.Part
}

type mstkInputGroup struct {
	input   string
	name    string
	entries []mstkPartEntry
	bMin    math3d.Vec3
	bMax    math3d.Vec3
	hasVert bool
}

func mstkNormalizeOptions(o *StackOptions) error {
	layout, err := ParseStackLayout(string(o.Layout))
	if err != nil {
		return fmt.Errorf("stack: %w", err)
	}
	o.Layout = layout

	align, err := ParseStackAlign(string(o.Align))
	if err != nil {
		return fmt.Errorf("stack: %w", err)
	}
	o.Align = align

	if math.IsNaN(o.Gap) || math.IsInf(o.Gap, 0) || o.Gap < 0 {
		return fmt.Errorf("stack: gap must be finite and >= 0, got %v", o.Gap)
	}
	if o.Cols < 0 {
		return fmt.Errorf("stack: cols must be >= 0, got %d", o.Cols)
	}
	if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 {
		return fmt.Errorf("stack: radius must be finite and >= 0, got %v", o.Radius)
	}
	return nil
}

// StackGLBs loads 2 or more GLB files, arranges them with exact bounding-box contact according to opts,
// preserves all materials and vertex attributes without index collisions, and writes a single deterministic GLB to outPath.
func StackGLBs(inPaths []string, outPath string, opts StackOptions) (StackReport, error) {
	if len(inPaths) < 2 {
		return StackReport{}, fmt.Errorf("stack: need at least 2 input GLB files, got %d", len(inPaths))
	}
	if strings.TrimSpace(outPath) == "" {
		return StackReport{}, errors.New("stack: output path is required")
	}
	if err := mstkNormalizeOptions(&opts); err != nil {
		return StackReport{}, err
	}

	builts := make([]*scenemodel.Built, len(inPaths))
	for i, p := range inPaths {
		b, err := mstkLoadGLB(p)
		if err != nil {
			return StackReport{}, fmt.Errorf("stack: load %q: %w", p, err)
		}
		builts[i] = b
	}

	combined, rep, err := mstkCombineBuilt(builts, inPaths, outPath, opts)
	if err != nil {
		return StackReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(combined, nil)
	if err != nil {
		return StackReport{}, fmt.Errorf("stack: export GLB: %w", err)
	}
	if err := mstkWriteFileAtomic(outPath, glbBytes); err != nil {
		return StackReport{}, fmt.Errorf("stack: write %q: %w", outPath, err)
	}
	return rep, nil
}

func mstkLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_stack_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML("asset", "asset", base), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, errors.New(d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, errors.New("empty built scene")
	}
	return sc.Built, nil
}

func mstkCombineBuilt(inputs []*scenemodel.Built, inPaths []string, outPath string, opts StackOptions) (*scenemodel.Built, StackReport, error) {
	groups := make([]mstkInputGroup, len(inputs))
	totalParts := 0

	for i, b := range inputs {
		if b == nil {
			return nil, StackReport{}, fmt.Errorf("stack: input %d is nil", i)
		}
		g := &groups[i]
		g.input = inPaths[i]
		g.name = mstkStem(inPaths[i], i)
		g.bMin = math3d.Vec3{X: float32(math.Inf(1)), Y: float32(math.Inf(1)), Z: float32(math.Inf(1))}
		g.bMax = math3d.Vec3{X: float32(math.Inf(-1)), Y: float32(math.Inf(-1)), Z: float32(math.Inf(-1))}

		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			if d.Node != nil && (!d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled()) {
				continue
			}
			worldMat := math3d.Mat4Identity()
			if d.Node != nil {
				worldMat = d.Node.WorldMatrix()
			}
			for pi := range d.Parts {
				p := d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				baked := mstkBakePartWorld(p, worldMat)
				if len(baked.Mesh.Indices) < 3 {
					continue
				}
				totalParts++
				for _, v := range baked.Mesh.Positions {
					if !g.hasVert {
						g.bMin, g.bMax = v, v
						g.hasVert = true
					} else {
						g.bMin = mstkMinVec3(g.bMin, v)
						g.bMax = mstkMaxVec3(g.bMax, v)
					}
				}
				g.entries = append(g.entries, mstkPartEntry{
					inputIdx:  i,
					origMatID: p.MaterialID,
					part:      baked,
				})
			}
		}
		if !g.hasVert {
			return nil, StackReport{}, fmt.Errorf("stack: input %q contains no renderable triangles", inPaths[i])
		}
	}

	if totalParts == 0 {
		return nil, StackReport{}, errors.New("stack: inputs contain no renderable triangles")
	}

	// Compute per-input layout translation offsets in float64 precision.
	offsets := mstkComputeOffsets(groups, opts)

	// Apply per-input offsets to vertex positions.
	allEntries := make([]mstkPartEntry, 0, totalParts)
	for i := range groups {
		off32 := math3d.Vec3{
			X: float32(offsets[i][0]),
			Y: float32(offsets[i][1]),
			Z: float32(offsets[i][2]),
		}
		for ei := range groups[i].entries {
			e := groups[i].entries[ei]
			if off32.X != 0 || off32.Y != 0 || off32.Z != 0 {
				mstkTranslatePositions(e.part.Mesh.Positions, off32)
			}
			allEntries = append(allEntries, e)
		}
	}

	// Optional final grounding (minY == 0) and XZ centering around origin.
	if opts.Ground || opts.CenterXZ {
		cMin, cMax, ok := mstkEntriesBounds(allEntries)
		if ok {
			var shift [3]float64
			if opts.Ground {
				shift[1] = -float64(cMin.Y)
			}
			if opts.CenterXZ {
				shift[0] = -(float64(cMin.X) + float64(cMax.X)) * 0.5
				shift[2] = -(float64(cMin.Z) + float64(cMax.Z)) * 0.5
			}
			shift32 := math3d.Vec3{
				X: float32(shift[0]),
				Y: float32(shift[1]),
				Z: float32(shift[2]),
			}
			if shift32.X != 0 || shift32.Y != 0 || shift32.Z != 0 {
				for i := range allEntries {
					mstkTranslatePositions(allEntries[i].part.Mesh.Positions, shift32)
				}
				for i := range offsets {
					offsets[i][0] += shift[0]
					offsets[i][1] += shift[1]
					offsets[i][2] += shift[2]
				}
			}
		}
	}

	// Remap materials per (inputIdx, origMatID) so materials from different GLBs never collide.
	type matKey struct {
		inputIdx  int
		origMatID uint32
	}
	matMap := make(map[matKey]uint32)
	var nextMatID uint32 = 1
	finalParts := make([]scenemodel.Part, len(allEntries))
	for i := range allEntries {
		e := allEntries[i]
		k := matKey{inputIdx: e.inputIdx, origMatID: e.origMatID}
		id, ok := matMap[k]
		if !ok {
			id = nextMatID
			nextMatID++
			matMap[k] = id
		}
		e.part.MaterialID = id
		e.part.MeshID = uint32(i + 1)
		finalParts[i] = e.part
	}

	// Compute final bounds and totals.
	aabb := math3d.AABBEmpty()
	var bMin, bMax math3d.Vec3
	hasVert := false
	totalVerts := 0
	totalTris := 0
	for i := range finalParts {
		totalVerts += len(finalParts[i].Mesh.Positions)
		totalTris += len(finalParts[i].Mesh.Indices) / 3
		for _, v := range finalParts[i].Mesh.Positions {
			aabb = aabb.ExpandPoint(v)
			if !hasVert {
				bMin, bMax = v, v
				hasVert = true
			} else {
				bMin = mstkMinVec3(bMin, v)
				bMax = mstkMaxVec3(bMax, v)
			}
		}
	}

	placements := make([]StackPlacement, len(groups))
	for i := range groups {
		g := &groups[i]
		placements[i] = StackPlacement{
			Input: g.input,
			Name:  g.name,
			Offset: [3]float64{
				mstkRound6(offsets[i][0]),
				mstkRound6(offsets[i][1]),
				mstkRound6(offsets[i][2]),
			},
			Size: [3]float64{
				mstkRound6(float64(g.bMax.X) - float64(g.bMin.X)),
				mstkRound6(float64(g.bMax.Y) - float64(g.bMin.Y)),
				mstkRound6(float64(g.bMax.Z) - float64(g.bMin.Z)),
			},
		}
	}

	rep := StackReport{
		Inputs:         append([]string(nil), inPaths...),
		Output:         outPath,
		Layout:         opts.Layout,
		Count:          len(groups),
		TotalVertices:  totalVerts,
		TotalTriangles: totalTris,
		TotalMaterials: int(nextMatID - 1),
		BoundsMin:      [3]float64{mstkRound6(float64(bMin.X)), mstkRound6(float64(bMin.Y)), mstkRound6(float64(bMin.Z))},
		BoundsMax:      [3]float64{mstkRound6(float64(bMax.X)), mstkRound6(float64(bMax.Y)), mstkRound6(float64(bMax.Z))},
		Placements:     placements,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("stacked")
	node.SetParent(root, false)
	node.SetLocalBounds(aabb)

	out := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stacked": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stacked",
			Parts:  finalParts,
		}},
		Meshes:    len(finalParts),
		Materials: rep.TotalMaterials,
	}
	return out, rep, nil
}

func mstkComputeOffsets(groups []mstkInputGroup, opts StackOptions) [][3]float64 {
	n := len(groups)
	offsets := make([][3]float64, n)

	switch opts.Layout {
	case StackLayoutStackY:
		cursorY := 0.0
		for i := range groups {
			g := &groups[i]
			h := float64(g.bMax.Y) - float64(g.bMin.Y)
			offsets[i] = [3]float64{
				mstkAlignCoord(float64(g.bMin.X), float64(g.bMax.X), opts.Align),
				cursorY - float64(g.bMin.Y),
				mstkAlignCoord(float64(g.bMin.Z), float64(g.bMax.Z), opts.Align),
			}
			cursorY += h + opts.Gap
		}

	case StackLayoutRowX:
		cursorX := 0.0
		for i := range groups {
			g := &groups[i]
			w := float64(g.bMax.X) - float64(g.bMin.X)
			offsets[i] = [3]float64{
				cursorX - float64(g.bMin.X),
				-float64(g.bMin.Y),
				mstkAlignCoord(float64(g.bMin.Z), float64(g.bMax.Z), opts.Align),
			}
			cursorX += w + opts.Gap
		}

	case StackLayoutRowZ:
		cursorZ := 0.0
		for i := range groups {
			g := &groups[i]
			d := float64(g.bMax.Z) - float64(g.bMin.Z)
			offsets[i] = [3]float64{
				mstkAlignCoord(float64(g.bMin.X), float64(g.bMax.X), opts.Align),
				-float64(g.bMin.Y),
				cursorZ - float64(g.bMin.Z),
			}
			cursorZ += d + opts.Gap
		}

	case StackLayoutGrid:
		cols := opts.Cols
		if cols <= 0 {
			cols = int(math.Ceil(math.Sqrt(float64(n))))
		}
		if cols < 1 {
			cols = 1
		}
		if cols > n {
			cols = n
		}
		rows := (n + cols - 1) / cols
		colW := make([]float64, cols)
		rowD := make([]float64, rows)
		for i := range groups {
			g := &groups[i]
			r := i / cols
			c := i % cols
			w := float64(g.bMax.X) - float64(g.bMin.X)
			d := float64(g.bMax.Z) - float64(g.bMin.Z)
			if w > colW[c] {
				colW[c] = w
			}
			if d > rowD[r] {
				rowD[r] = d
			}
		}
		colX := make([]float64, cols)
		for c := 1; c < cols; c++ {
			colX[c] = colX[c-1] + colW[c-1] + opts.Gap
		}
		rowZ := make([]float64, rows)
		for r := 1; r < rows; r++ {
			rowZ[r] = rowZ[r-1] + rowD[r-1] + opts.Gap
		}
		for i := range groups {
			g := &groups[i]
			r := i / cols
			c := i % cols
			w := float64(g.bMax.X) - float64(g.bMin.X)
			d := float64(g.bMax.Z) - float64(g.bMin.Z)
			offsets[i] = [3]float64{
				colX[c] + mstkCellAlign(colW[c], w, opts.Align) - float64(g.bMin.X),
				-float64(g.bMin.Y),
				rowZ[r] + mstkCellAlign(rowD[r], d, opts.Align) - float64(g.bMin.Z),
			}
		}

	case StackLayoutCircle:
		radius := opts.Radius
		if radius <= 0 {
			maxSpan := 0.0
			for i := range groups {
				g := &groups[i]
				w := float64(g.bMax.X) - float64(g.bMin.X)
				d := float64(g.bMax.Z) - float64(g.bMin.Z)
				span := math.Hypot(w, d)
				if span > maxSpan {
					maxSpan = span
				}
			}
			chord := maxSpan + opts.Gap
			sinHalf := math.Sin(math.Pi / float64(n))
			if sinHalf > 1e-9 {
				radius = chord / (2 * sinHalf)
			} else {
				radius = chord
			}
		}
		for i := range groups {
			g := &groups[i]
			angle := 2 * math.Pi * float64(i) / float64(n)
			cx := (float64(g.bMin.X) + float64(g.bMax.X)) * 0.5
			cz := (float64(g.bMin.Z) + float64(g.bMax.Z)) * 0.5
			offsets[i] = [3]float64{
				radius*math.Cos(angle) - cx,
				-float64(g.bMin.Y),
				radius*math.Sin(angle) - cz,
			}
		}
	}

	return offsets
}

func mstkAlignCoord(minV, maxV float64, align StackAlign) float64 {
	switch align {
	case StackAlignMin:
		return -minV
	case StackAlignMax:
		return -maxV
	default:
		return -(minV + maxV) * 0.5
	}
}

func mstkCellAlign(cellSpan, itemSpan float64, align StackAlign) float64 {
	switch align {
	case StackAlignMin:
		return 0
	case StackAlignMax:
		return cellSpan - itemSpan
	default:
		return (cellSpan - itemSpan) * 0.5
	}
}

func mstkStem(path string, idx int) string {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		return fmt.Sprintf("item_%d", idx)
	}
	return stem
}

func mstkBakePartWorld(p scenemodel.Part, world math3d.Mat4) scenemodel.Part {
	out := scenemodel.Part{
		MeshID:     p.MeshID,
		MaterialID: p.MaterialID,
		Material:   p.Material,
	}

	src := p.Mesh
	nVerts := len(src.Positions)
	identity := world.ApproxEqual(math3d.Mat4Identity(), 1e-6)
	flipWinding := !identity && world.Det() < 0

	pos := make([]math3d.Vec3, nVerts)
	if identity {
		copy(pos, src.Positions)
	} else {
		for i, v := range src.Positions {
			pos[i] = world.TransformPoint(v)
		}
	}

	var nrm []math3d.Vec3
	if len(src.Normals) == nVerts {
		nrm = make([]math3d.Vec3, nVerts)
		if identity {
			copy(nrm, src.Normals)
		} else {
			nMat := world
			if inv, ok := world.Inverse(); ok {
				nMat = inv.Transpose()
			}
			for i, v := range src.Normals {
				n := nMat.TransformDir(v)
				if l := n.Len(); l > 1e-12 {
					n = n.Scale(1 / l)
				}
				nrm[i] = n
			}
		}
	}

	var tan []math3d.Vec4
	if len(src.Tangents) == nVerts {
		tan = make([]math3d.Vec4, nVerts)
		if identity {
			copy(tan, src.Tangents)
		} else {
			for i, t := range src.Tangents {
				d := world.TransformDir(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
				if l := d.Len(); l > 1e-12 {
					d = d.Scale(1 / l)
				}
				w := t.W
				if flipWinding {
					w = -w
				}
				tan[i] = math3d.Vec4{X: d.X, Y: d.Y, Z: d.Z, W: w}
			}
		}
	}

	var uvs []math3d.Vec2
	if len(src.UVs) == nVerts {
		uvs = make([]math3d.Vec2, nVerts)
		copy(uvs, src.UVs)
	}

	var uv2s []math3d.Vec2
	if len(src.UV2s) == nVerts {
		uv2s = make([]math3d.Vec2, nVerts)
		copy(uv2s, src.UV2s)
	}

	var linColors []math3d.Vec4
	if len(p.VertexColors) == nVerts {
		linColors = make([]math3d.Vec4, nVerts)
		copy(linColors, p.VertexColors)
	} else if len(src.LinearColors) == nVerts {
		linColors = make([]math3d.Vec4, nVerts)
		copy(linColors, src.LinearColors)
	}

	var packedColors []core.Color
	if len(src.Colors) == nVerts {
		packedColors = make([]core.Color, nVerts)
		copy(packedColors, src.Colors)
	}

	var idx []uint32
	if len(src.Indices) > 0 {
		triLen := (len(src.Indices) / 3) * 3
		idx = make([]uint32, triLen)
		copy(idx, src.Indices[:triLen])
	} else {
		triLen := (nVerts / 3) * 3
		idx = make([]uint32, triLen)
		for i := range triLen {
			idx[i] = uint32(i)
		}
	}
	if flipWinding {
		for i := 0; i+2 < len(idx); i += 3 {
			idx[i+1], idx[i+2] = idx[i+2], idx[i+1]
		}
	}

	out.Mesh = render3d.Mesh{
		Positions:    pos,
		Normals:      nrm,
		UVs:          uvs,
		UV2s:         uv2s,
		Tangents:     tan,
		Colors:       packedColors,
		LinearColors: linColors,
		Indices:      idx,
	}
	out.VertexColors = linColors
	return out
}

func mstkTranslatePositions(pos []math3d.Vec3, off math3d.Vec3) {
	for i := range pos {
		pos[i].X += off.X
		pos[i].Y += off.Y
		pos[i].Z += off.Z
	}
}

func mstkEntriesBounds(entries []mstkPartEntry) (math3d.Vec3, math3d.Vec3, bool) {
	var bMin, bMax math3d.Vec3
	ok := false
	for i := range entries {
		for _, v := range entries[i].part.Mesh.Positions {
			if !ok {
				bMin, bMax = v, v
				ok = true
			} else {
				bMin = mstkMinVec3(bMin, v)
				bMax = mstkMaxVec3(bMax, v)
			}
		}
	}
	return bMin, bMax, ok
}

func mstkMinVec3(a, b math3d.Vec3) math3d.Vec3 {
	if b.X < a.X {
		a.X = b.X
	}
	if b.Y < a.Y {
		a.Y = b.Y
	}
	if b.Z < a.Z {
		a.Z = b.Z
	}
	return a
}

func mstkMaxVec3(a, b math3d.Vec3) math3d.Vec3 {
	if b.X > a.X {
		a.X = b.X
	}
	if b.Y > a.Y {
		a.Y = b.Y
	}
	if b.Z > a.Z {
		a.Z = b.Z
	}
	return a
}

func mstkRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func mstkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-stack-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
