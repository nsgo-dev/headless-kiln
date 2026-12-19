package scenevetclinic

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

const (
	// DefaultTrimSheetWidth is the world-space width in metres mapped to U=[0,1] when omitted.
	DefaultTrimSheetWidth = 1.0
	// DefaultTrimSheetSize is the reference texture resolution in pixels used for pixel padding and guide rendering.
	DefaultTrimSheetSize = 1024
	// DefaultTrimNarrowThreshold is the default world-space width/height threshold in metres for the "narrow" matcher.
	DefaultTrimNarrowThreshold = 0.25
	// trimCoplanarAngleDeg is the maximum dihedral angle in degrees between adjacent triangles merged into one planar chart.
	trimCoplanarAngleDeg = 5.0
	// trimVerticalNormalThreshold is cos(45 deg), separating top/bottom faces from side faces.
	trimVerticalNormalThreshold = 0.7071067811865476
)

// TrimSheetSpec describes a declarative game-environment trim-sheet layout (*.trim.yaml).
type TrimSheetSpec struct {
	Width           float64         `yaml:"width" json:"width"`
	Size            int             `yaml:"size,omitempty" json:"size,omitempty"`
	Padding         float64         `yaml:"padding,omitempty" json:"padding,omitempty"`
	NarrowThreshold float64         `yaml:"narrowThreshold,omitempty" json:"narrowThreshold,omitempty"`
	Strips          []TrimStripSpec `yaml:"strips" json:"strips"`
}

// TrimStripSpec defines one named UV band/region in a trim sheet and the face matcher rule that routes geometry onto it.
type TrimStripSpec struct {
	Name  string      `yaml:"name" json:"name"`
	U0    float64     `yaml:"u0,omitempty" json:"u0"`
	V0    float64     `yaml:"v0,omitempty" json:"v0"`
	U1    float64     `yaml:"u1,omitempty" json:"u1"`
	V1    float64     `yaml:"v1,omitempty" json:"v1"`
	Rect  *[4]float64 `yaml:"rect,omitempty" json:"-"`
	TileU bool        `yaml:"tileU,omitempty" json:"tileU,omitempty"`
	// TileV lets trim hotspot overflow a rect along V; trim map tiles along U only.
	TileV bool `yaml:"tileV,omitempty" json:"tileV,omitempty"`
	// Tags label a rect for trim hotspot -tags; "tileable-u" and "tileable-v" also set TileU and TileV.
	Tags    []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	Padding *float64 `yaml:"padding,omitempty" json:"padding,omitempty"`
	Match   string   `yaml:"match,omitempty" json:"match"`

	// compiled holds parsed matcher clauses populated by ParseTrimSheetSpec / normalizeTrimSheetSpec.
	compiled []trimMatcherClause
}

// TrimStripStats summarizes the geometry mapped onto one trim-sheet strip.
type TrimStripStats struct {
	Name      string  `json:"name"`
	Match     string  `json:"match"`
	U0        float64 `json:"u0"`
	V0        float64 `json:"v0"`
	U1        float64 `json:"u1"`
	V1        float64 `json:"v1"`
	TileU     bool    `json:"tileU,omitempty"`
	Triangles int     `json:"triangles"`
	Area      float64 `json:"area"`
}

// TrimMapReport summarizes the result of MapBuiltTrimSheet.
type TrimMapReport struct {
	Width              float64          `json:"width"`
	Size               int              `json:"size"`
	TotalTriangles     int              `json:"totalTriangles"`
	MappedTriangles    int              `json:"mappedTriangles"`
	UnmatchedTriangles int              `json:"unmatchedTriangles,omitempty"`
	TotalArea          float64          `json:"totalArea"`
	Strips             []TrimStripStats `json:"strips"`
}

type trimMatcherKind int

const (
	trimMatchDefault trimMatcherKind = iota
	trimMatchTop
	trimMatchBottom
	trimMatchSides
	trimMatchNarrow
	trimMatchMaterial
	trimMatchPart
	trimMatchHeight
)

type trimMatcherClause struct {
	kind      trimMatcherKind
	pattern   string
	minVal    float64
	maxVal    float64
	hasThresh bool
	thresh    float64
}

// LoadTrimSheetSpec reads and strictly parses a *.trim.yaml file from disk.
func LoadTrimSheetSpec(filePath string) (*TrimSheetSpec, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("trim sheet: %w", err)
	}
	spec, err := ParseTrimSheetSpec(data)
	if err != nil {
		return nil, fmt.Errorf("trim sheet %s: %w", filePath, err)
	}
	return spec, nil
}

// ParseTrimSheetSpec strictly decodes and validates a *.trim.yaml document.
func ParseTrimSheetSpec(data []byte) (*TrimSheetSpec, error) {
	var spec TrimSheetSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	if err := normalizeTrimSheetSpec(&spec); err != nil {
		return nil, err
	}
	return &spec, nil
}

func normalizeTrimSheetSpec(spec *TrimSheetSpec) error {
	if spec == nil {
		return errors.New("nil trim sheet spec")
	}
	if spec.Width == 0 {
		spec.Width = DefaultTrimSheetWidth
	}
	if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width <= 0 {
		return fmt.Errorf("width must be a positive finite number, got %v", spec.Width)
	}
	if spec.Size == 0 {
		spec.Size = DefaultTrimSheetSize
	}
	if spec.Size < 16 || spec.Size > 8192 {
		return fmt.Errorf("size must be between 16 and 8192, got %d", spec.Size)
	}
	if math.IsNaN(spec.Padding) || math.IsInf(spec.Padding, 0) || spec.Padding < 0 {
		return fmt.Errorf("padding must be >= 0, got %v", spec.Padding)
	}
	if math.IsNaN(spec.NarrowThreshold) || math.IsInf(spec.NarrowThreshold, 0) || spec.NarrowThreshold < 0 {
		return fmt.Errorf("narrowThreshold must be >= 0, got %v", spec.NarrowThreshold)
	}
	if len(spec.Strips) == 0 {
		return errors.New("strips must contain at least one strip")
	}

	seen := make(map[string]bool, len(spec.Strips))
	for i := range spec.Strips {
		st := &spec.Strips[i]
		st.Name = strings.TrimSpace(st.Name)
		if st.Name == "" {
			return fmt.Errorf("strip[%d]: name is required", i)
		}
		if seen[st.Name] {
			return fmt.Errorf("strip[%d]: duplicate strip name %q", i, st.Name)
		}
		seen[st.Name] = true

		if st.Rect != nil {
			st.U0, st.V0, st.U1, st.V1 = st.Rect[0], st.Rect[1], st.Rect[2], st.Rect[3]
		} else if st.U0 == 0 && st.U1 == 0 {
			st.U1 = 1.0
		}
		for _, pair := range []struct {
			k string
			v float64
		}{{"u0", st.U0}, {"v0", st.V0}, {"u1", st.U1}, {"v1", st.V1}} {
			if math.IsNaN(pair.v) || math.IsInf(pair.v, 0) || pair.v < 0 || pair.v > 1 {
				return fmt.Errorf("strip %q: %s must be in [0, 1], got %v", st.Name, pair.k, pair.v)
			}
		}
		if st.U0 >= st.U1 {
			return fmt.Errorf("strip %q: u0 (%v) must be < u1 (%v)", st.Name, st.U0, st.U1)
		}
		if st.V0 >= st.V1 {
			return fmt.Errorf("strip %q: v0 (%v) must be < v1 (%v)", st.Name, st.V0, st.V1)
		}
		if st.Padding != nil {
			p := *st.Padding
			if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 {
				return fmt.Errorf("strip %q: padding must be >= 0, got %v", st.Name, p)
			}
		}
		st.Tags = slices.Clone(st.Tags)
		for j, tag := range st.Tags {
			tag = strings.ToLower(strings.TrimSpace(tag))
			if tag == "" {
				return fmt.Errorf("strip %q: tag %d is empty", st.Name, j)
			}
			st.Tags[j] = tag
			switch tag {
			case "tileable-u":
				st.TileU = true
			case "tileable-v":
				st.TileV = true
			}
		}
		clauses, normMatch, err := parseTrimMatcher(st.Match)
		if err != nil {
			return fmt.Errorf("strip %q: %w", st.Name, err)
		}
		st.Match = normMatch
		st.compiled = clauses
	}
	return nil
}

func parseTrimMatcher(raw string) ([]trimMatcherClause, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "default") {
		return []trimMatcherClause{{kind: trimMatchDefault}}, "default", nil
	}
	parts := strings.Split(raw, "+")
	clauses := make([]trimMatcherClause, 0, len(parts))
	normParts := make([]string, 0, len(parts))
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			return nil, "", fmt.Errorf("empty matcher clause in %q", raw)
		}
		lower := strings.ToLower(tok)
		switch {
		case lower == "default":
			clauses = append(clauses, trimMatcherClause{kind: trimMatchDefault})
			normParts = append(normParts, "default")
		case lower == "top":
			clauses = append(clauses, trimMatcherClause{kind: trimMatchTop})
			normParts = append(normParts, "top")
		case lower == "bottom":
			clauses = append(clauses, trimMatcherClause{kind: trimMatchBottom})
			normParts = append(normParts, "bottom")
		case lower == "sides":
			clauses = append(clauses, trimMatcherClause{kind: trimMatchSides})
			normParts = append(normParts, "sides")
		case lower == "narrow":
			clauses = append(clauses, trimMatcherClause{kind: trimMatchNarrow})
			normParts = append(normParts, "narrow")
		case strings.HasPrefix(lower, "narrow:"):
			valStr := strings.TrimSpace(tok[len("narrow:"):])
			v, err := strconv.ParseFloat(valStr, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
				return nil, "", fmt.Errorf("invalid narrow threshold %q", tok)
			}
			clauses = append(clauses, trimMatcherClause{kind: trimMatchNarrow, hasThresh: true, thresh: v})
			normParts = append(normParts, "narrow:"+valStr)
		case strings.HasPrefix(lower, "material:"):
			pat := strings.TrimSpace(tok[len("material:"):])
			if pat == "" {
				return nil, "", fmt.Errorf("material matcher requires a glob pattern")
			}
			if _, err := path.Match(pat, ""); err != nil {
				return nil, "", fmt.Errorf("invalid material glob %q: %w", pat, err)
			}
			clauses = append(clauses, trimMatcherClause{kind: trimMatchMaterial, pattern: pat})
			normParts = append(normParts, "material:"+pat)
		case strings.HasPrefix(lower, "part:"):
			pat := strings.TrimSpace(tok[len("part:"):])
			if pat == "" {
				return nil, "", fmt.Errorf("part matcher requires a glob pattern")
			}
			if _, err := path.Match(pat, ""); err != nil {
				return nil, "", fmt.Errorf("invalid part glob %q: %w", pat, err)
			}
			clauses = append(clauses, trimMatcherClause{kind: trimMatchPart, pattern: pat})
			normParts = append(normParts, "part:"+pat)
		case strings.HasPrefix(lower, "height:"):
			spec := strings.TrimSpace(tok[len("height:"):])
			if !strings.HasPrefix(spec, "[") || !strings.HasSuffix(spec, "]") {
				return nil, "", fmt.Errorf("height matcher expects height:[min,max], got %q", tok)
			}
			inner := strings.TrimSpace(spec[1 : len(spec)-1])
			loStr, hiStr, ok := strings.Cut(inner, ",")
			if !ok {
				return nil, "", fmt.Errorf("height matcher expects height:[min,max], got %q", tok)
			}
			lo, err1 := strconv.ParseFloat(strings.TrimSpace(loStr), 64)
			hi, err2 := strconv.ParseFloat(strings.TrimSpace(hiStr), 64)
			if err1 != nil || err2 != nil || math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsNaN(hi) || math.IsInf(hi, 0) {
				return nil, "", fmt.Errorf("height matcher bounds must be finite numbers, got %q", tok)
			}
			if lo > hi {
				return nil, "", fmt.Errorf("height matcher min (%v) must be <= max (%v)", lo, hi)
			}
			clauses = append(clauses, trimMatcherClause{kind: trimMatchHeight, minVal: lo, maxVal: hi})
			normParts = append(normParts, fmt.Sprintf("height:[%g,%g]", lo, hi))
		default:
			return nil, "", fmt.Errorf("unknown matcher %q (want top, bottom, sides, narrow, material:<glob>, part:<glob>, height:[min,max] or default)", tok)
		}
	}
	return clauses, strings.Join(normParts, "+"), nil
}

// MapBuiltTrimSheet classifies every coplanar chart of visible drawables in b (or objectID and its descendants when non-empty) against spec's strip rules in priority order, projects each chart cleanly into its matched strip's UV region (tiling world-scale along U when tileU is true), splits vertices cleanly across strip boundaries, and regenerates glTF tangents.
func MapBuiltTrimSheet(b *scenemodel.Built, objectID string, spec *TrimSheetSpec) (TrimMapReport, error) {
	if b == nil {
		return TrimMapReport{}, errors.New("trim map: nil built scene")
	}
	if spec == nil {
		return TrimMapReport{}, errors.New("trim map: nil trim sheet spec")
	}
	// Work on a normalized copy so programmatic callers don't have to call ParseTrimSheetSpec.
	norm := *spec
	norm.Strips = make([]TrimStripSpec, len(spec.Strips))
	copy(norm.Strips, spec.Strips)
	if err := normalizeTrimSheetSpec(&norm); err != nil {
		return TrimMapReport{}, fmt.Errorf("trim map: %w", err)
	}

	refs, err := collectTrimParts(b, objectID)
	if err != nil {
		return TrimMapReport{}, fmt.Errorf("trim map: %w", err)
	}

	// Compute overall world bounding extent across target parts for relative narrow detection.
	var bbMin, bbMax [3]float64
	hasBB := false
	for _, ref := range refs {
		for _, pos := range ref.src.Positions {
			wp := ref.srcWM.TransformPoint(pos)
			x, y, z := float64(wp.X), float64(wp.Y), float64(wp.Z)
			if !hasBB {
				bbMin = [3]float64{x, y, z}
				bbMax = [3]float64{x, y, z}
				hasBB = true
			} else {
				bbMin[0], bbMin[1], bbMin[2] = min(bbMin[0], x), min(bbMin[1], y), min(bbMin[2], z)
				bbMax[0], bbMax[1], bbMax[2] = max(bbMax[0], x), max(bbMax[1], y), max(bbMax[2], z)
			}
		}
	}
	modelMaxDim := 0.0
	if hasBB {
		modelMaxDim = max(bbMax[0]-bbMin[0], max(bbMax[1]-bbMin[1], bbMax[2]-bbMin[2]))
	}

	rep := TrimMapReport{
		Width:  norm.Width,
		Size:   norm.Size,
		Strips: make([]TrimStripStats, len(norm.Strips)),
	}
	for i, st := range norm.Strips {
		rep.Strips[i] = TrimStripStats{
			Name:  st.Name,
			Match: st.Match,
			U0:    st.U0,
			V0:    st.V0,
			U1:    st.U1,
			V1:    st.V1,
			TileU: st.TileU,
		}
	}

	stripAreas := make([]float64, len(norm.Strips))
	totalArea := 0.0

	for _, ref := range refs {
		p := &ref.d.Parts[ref.pi]
		src := ref.src

		pos, tri, normals, areas, edges := sceneuvproject.ExtractWeldedMesh(src, ref.srcWM)
		triCount := len(tri)
		if triCount == 0 {
			continue
		}

		chartTris, chartNormals := trimPlanarCharts(tri, normals, areas, edges)
		indexed := len(src.Indices) >= 3
		cornerUV := trimExistingCornerUVs(p, src, triCount)

		// Encode both chart index and strip index in triChart so vertices split cleanly across strip boundaries.
		finalTriGroup := make([]int, triCount)

		for ci, tris := range chartTris {
			n := chartNormals[ci]
			uAxis, vUp := trimChartBasis(n)

			minU, maxU := math.Inf(1), math.Inf(-1)
			minV, maxV := math.Inf(1), math.Inf(-1)
			var chartArea, sumCenterY float64

			for _, t := range tris {
				ta := areas[t]
				chartArea += ta
				var cy float64
				for k := range 3 {
					vi := t*3 + k
					if indexed {
						vi = int(src.Indices[vi])
					}
					var pt [3]float64
					if vi < len(pos) {
						pt = pos[vi]
					}
					cy += pt[1]
					ru := sceneuvproject.UvDot3(pt, uAxis)
					rv := -sceneuvproject.UvDot3(pt, vUp)
					minU, maxU = min(minU, ru), max(maxU, ru)
					minV, maxV = min(minV, rv), max(maxV, rv)
				}
				w := max(ta, 1e-12)
				sumCenterY += (cy / 3.0) * w
			}

			extentU := maxU - minU
			extentV := maxV - minV
			totalW := 0.0
			for _, t := range tris {
				totalW += max(areas[t], 1e-12)
			}
			centerY := sumCenterY / max(totalW, 1e-12)

			ctx := trimChartContext{
				normal:      n,
				extentU:     extentU,
				extentV:     extentV,
				centerY:     centerY,
				modelMaxDim: modelMaxDim,
				nodeName:    ref.nodeName,
				objectID:    ref.d.Object,
				partLabel:   ref.partLabel,
				matName:     ref.matName,
			}

			stripIdx := matchTrimStrip(&norm, ctx)
			rep.TotalTriangles += len(tris)
			totalArea += chartArea

			if stripIdx < 0 {
				rep.UnmatchedTriangles += len(tris)
				for _, t := range tris {
					finalTriGroup[t] = -(ci + 1)
				}
				continue
			}

			st := &norm.Strips[stripIdx]
			rep.MappedTriangles += len(tris)
			rep.Strips[stripIdx].Triangles += len(tris)
			stripAreas[stripIdx] += chartArea

			padPx := norm.Padding
			if st.Padding != nil {
				padPx = *st.Padding
			}
			padUV := padPx / float64(norm.Size)
			maxPadV := (st.V1 - st.V0) * 0.49
			maxPadU := (st.U1 - st.U0) * 0.49
			padV := min(padUV, maxPadV)
			padU := min(padUV, maxPadU)

			vMin := st.V0 + padV
			vMax := st.V1 - padV
			uMin := st.U0 + padU
			uMax := st.U1 - padU

			groupID := stripIdx*(len(chartTris)+1) + ci
			for _, t := range tris {
				finalTriGroup[t] = groupID
				for k := range 3 {
					vi := t*3 + k
					if indexed {
						vi = int(src.Indices[vi])
					}
					var pt [3]float64
					if vi < len(pos) {
						pt = pos[vi]
					}
					ru := sceneuvproject.UvDot3(pt, uAxis)
					rv := -sceneuvproject.UvDot3(pt, vUp)

					var v float64
					if extentV > 1e-9 {
						v = vMin + ((rv-minV)/extentV)*(vMax-vMin)
					} else {
						v = 0.5 * (vMin + vMax)
					}

					var u float64
					if st.TileU {
						if st.U0 == 0 && st.U1 == 1 {
							u = ru / norm.Width
						} else {
							u = st.U0 + (ru-minU)/norm.Width
						}
					} else if extentU > 1e-9 {
						u = uMin + ((ru-minU)/extentU)*(uMax-uMin)
					} else {
						u = 0.5 * (uMin + uMax)
					}
					cornerUV[t*3+k] = [2]float64{u, v}
				}
			}
		}

		if err := ref.writeUV(cornerUV, finalTriGroup); err != nil {
			return TrimMapReport{}, fmt.Errorf("trim map: %w", err)
		}
	}

	rep.TotalArea = scenecore3.Round4Topo(totalArea)
	for i := range rep.Strips {
		rep.Strips[i].Area = scenecore3.Round4Topo(stripAreas[i])
	}
	return rep, nil
}

type trimChartContext struct {
	normal      [3]float64
	extentU     float64
	extentV     float64
	centerY     float64
	modelMaxDim float64
	nodeName    string
	objectID    string
	partLabel   string
	matName     string
}

func matchTrimStrip(spec *TrimSheetSpec, ctx trimChartContext) int {
	for i := range spec.Strips {
		if matchTrimClauses(spec, spec.Strips[i].compiled, ctx) {
			return i
		}
	}
	return -1
}

func matchTrimClauses(spec *TrimSheetSpec, clauses []trimMatcherClause, ctx trimChartContext) bool {
	for _, c := range clauses {
		switch c.kind {
		case trimMatchDefault:
			continue
		case trimMatchTop:
			if ctx.normal[1] < trimVerticalNormalThreshold {
				return false
			}
		case trimMatchBottom:
			if ctx.normal[1] > -trimVerticalNormalThreshold {
				return false
			}
		case trimMatchSides:
			if math.Abs(ctx.normal[1]) >= trimVerticalNormalThreshold {
				return false
			}
		case trimMatchNarrow:
			minDim := min(ctx.extentU, ctx.extentV)
			maxDim := max(ctx.extentU, ctx.extentV)
			if c.hasThresh {
				if minDim > c.thresh+1e-9 {
					return false
				}
			} else if spec.NarrowThreshold > 0 {
				if minDim > spec.NarrowThreshold+1e-9 {
					return false
				}
			} else {
				if minDim > DefaultTrimNarrowThreshold+1e-9 {
					return false
				}
				elongated := maxDim > 1e-9 && (minDim/maxDim) <= 0.35
				tinyRelative := ctx.modelMaxDim > 1e-9 && minDim <= 0.15*ctx.modelMaxDim
				if !elongated && !tinyRelative {
					return false
				}
			}
		case trimMatchMaterial:
			ok, _ := path.Match(c.pattern, ctx.matName)
			if !ok {
				return false
			}
		case trimMatchPart:
			if !scenelod.MatchPart(c.pattern, ctx.nodeName, ctx.objectID, ctx.partLabel, ctx.matName) {
				return false
			}
		case trimMatchHeight:
			if ctx.centerY < c.minVal-1e-9 || ctx.centerY > c.maxVal+1e-9 {
				return false
			}
		}
	}
	return true
}

// trimChartBasis computes a right-handed 2D basis (uAxis, vUp) on the plane with unit normal n.
// For walls and sloped faces, vUp points upward (+Y projected onto the plane) so V=v0 is at the top and V=v1 is at the bottom, and uAxis runs horizontally unmirrored from outside.
// For top/bottom faces, vUp points toward -Z/+Z matching TileProjectUV.
func trimChartBasis(n [3]float64) (uAxis, vUp [3]float64) {
	if math.Abs(n[1]) < trimVerticalNormalThreshold {
		refUp := [3]float64{0, 1, 0}
		uAxis = sceneuvproject.UvNorm3(trimCross3(refUp, n), [3]float64{1, 0, 0})
		vUp = sceneuvproject.UvNorm3(trimCross3(n, uAxis), refUp)
		return uAxis, vUp
	}
	ref := [3]float64{0, 0, -1}
	if n[1] < 0 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis = sceneuvproject.UvNorm3(trimCross3(ref, n), [3]float64{1, 0, 0})
	vUp = sceneuvproject.UvNorm3(trimCross3(n, uAxis), ref)
	return uAxis, vUp
}

func trimCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

// RenderTrimGuide renders a crisp labeled, color-coded PNG showing every strip's exact UV band boundaries, pixel padding inset, and U-tiling markers.
func RenderTrimGuide(spec *TrimSheetSpec, size int) (*image.RGBA, error) {
	if spec == nil {
		return nil, errors.New("trim guide: nil trim sheet spec")
	}
	norm := *spec
	norm.Strips = make([]TrimStripSpec, len(spec.Strips))
	copy(norm.Strips, spec.Strips)
	if err := normalizeTrimSheetSpec(&norm); err != nil {
		return nil, fmt.Errorf("trim guide: %w", err)
	}
	if size == 0 {
		size = norm.Size
	}
	if size < 64 || size > 4096 {
		return nil, fmt.Errorf("trim guide: size must be between 64 and 4096, got %d", size)
	}

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	// Dark neutral canvas background.
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 24, 27, 34, 255
	}

	// Subtle 16x16 sub-grid and 4x4 major grid.
	subCol := color.RGBA{R: 34, G: 38, B: 46, A: 255}
	majCol := color.RGBA{R: 52, G: 58, B: 70, A: 255}
	for i := 1; i < 16; i++ {
		pos := i * size / 16
		col := subCol
		if i%4 == 0 {
			col = majCol
		}
		trimFillRect(img, image.Rect(0, pos, size, pos+1), col)
		trimFillRect(img, image.Rect(pos, 0, pos+1, size), col)
	}

	palette := [][2]color.RGBA{
		{{R: 52, G: 112, B: 178, A: 255}, {R: 120, G: 190, B: 255, A: 255}}, // steel blue
		{{R: 178, G: 102, B: 48, A: 255}, {R: 255, G: 180, B: 112, A: 255}}, // amber
		{{R: 54, G: 146, B: 108, A: 255}, {R: 120, G: 230, B: 178, A: 255}}, // emerald
		{{R: 156, G: 76, B: 132, A: 255}, {R: 238, G: 148, B: 208, A: 255}}, // plum
		{{R: 158, G: 138, B: 52, A: 255}, {R: 242, G: 218, B: 118, A: 255}}, // ochre
		{{R: 68, G: 138, B: 156, A: 255}, {R: 138, G: 222, B: 242, A: 255}}, // cyan
		{{R: 168, G: 72, B: 72, A: 255}, {R: 248, G: 140, B: 140, A: 255}},  // crimson
		{{R: 106, G: 96, B: 172, A: 255}, {R: 184, G: 174, B: 252, A: 255}}, // indigo
	}

	borderW := max(2, size/256)

	for i, st := range norm.Strips {
		pair := palette[i%len(palette)]
		fillCol := pair[0]
		edgeCol := pair[1]

		x0 := int(math.Round(st.U0 * float64(size)))
		y0 := int(math.Round(st.V0 * float64(size)))
		x1 := int(math.Round(st.U1 * float64(size)))
		y1 := int(math.Round(st.V1 * float64(size)))
		rect := image.Rect(x0, y0, x1, y1).Intersect(img.Rect)
		if rect.Empty() {
			continue
		}

		// Fill strip band with slight checkerboard modulation to make UV scale visually readable.
		cell := max(16, size/32)
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			rowOff := img.PixOffset(rect.Min.X, y)
			cy := y / cell
			for x := rect.Min.X; x < rect.Max.X; x++ {
				cx := x / cell
				r, g, b := int(fillCol.R), int(fillCol.G), int(fillCol.B)
				if (cx+cy)%2 == 1 {
					r = max(0, r-10)
					g = max(0, g-10)
					b = max(0, b-10)
				}
				o := rowOff + (x-rect.Min.X)*4
				img.Pix[o+0], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(r), uint8(g), uint8(b), 255
			}
		}

		// Draw world-scale vertical ticks when tileU is enabled.
		if st.TileU {
			tickCol := color.RGBA{
				R: uint8((int(fillCol.R) + int(edgeCol.R)) / 2),
				G: uint8((int(fillCol.G) + int(edgeCol.G)) / 2),
				B: uint8((int(fillCol.B) + int(edgeCol.B)) / 2),
				A: 255,
			}
			divs := 4
			for d := 1; d < divs; d++ {
				tx := rect.Min.X + d*rect.Dx()/divs
				for y := rect.Min.Y + borderW; y < rect.Max.Y-borderW; y += 6 {
					trimFillRect(img, image.Rect(tx, y, tx+1, min(y+3, rect.Max.Y-borderW)), tickCol)
				}
			}
		}

		// Draw crisp outer border.
		trimFillRect(img, image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+borderW), edgeCol)
		trimFillRect(img, image.Rect(rect.Min.X, rect.Max.Y-borderW, rect.Max.X, rect.Max.Y), edgeCol)
		trimFillRect(img, image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+borderW, rect.Max.Y), edgeCol)
		trimFillRect(img, image.Rect(rect.Max.X-borderW, rect.Min.Y, rect.Max.X, rect.Max.Y), edgeCol)

		// Draw padded inner safe-area dashed border when padding > 0.
		padPx := norm.Padding
		if st.Padding != nil {
			padPx = *st.Padding
		}
		if padPx > 0 {
			inset := int(math.Round(padPx * float64(size) / float64(norm.Size)))
			if inset > 0 && inset*2 < rect.Dx() && inset*2 < rect.Dy() {
				inner := image.Rect(rect.Min.X+inset, rect.Min.Y+inset, rect.Max.X-inset, rect.Max.Y-inset)
				dashCol := color.RGBA{R: 255, G: 255, B: 255, A: 255}
				for x := inner.Min.X; x < inner.Max.X; x += 8 {
					trimFillRect(img, image.Rect(x, inner.Min.Y, min(x+4, inner.Max.X), inner.Min.Y+1), dashCol)
					trimFillRect(img, image.Rect(x, inner.Max.Y-1, min(x+4, inner.Max.X), inner.Max.Y), dashCol)
				}
				for y := inner.Min.Y; y < inner.Max.Y; y += 8 {
					trimFillRect(img, image.Rect(inner.Min.X, y, inner.Min.X+1, min(y+4, inner.Max.Y)), dashCol)
					trimFillRect(img, image.Rect(inner.Max.X-1, y, inner.Max.X, min(y+4, inner.Max.Y)), dashCol)
				}
			}
		}

		// Render crisp uppercase label with dark backing pill.
		label := fmt.Sprintf("%s  V:%.2f-%.2f", strings.ToUpper(st.Name), st.V0, st.V1)
		if st.U0 != 0 || st.U1 != 1 {
			label = fmt.Sprintf("%s  U:%.2f-%.2f V:%.2f-%.2f", strings.ToUpper(st.Name), st.U0, st.U1, st.V0, st.V1)
		}
		if st.TileU {
			label += "  TILE-U"
		}
		if st.Match != "" {
			label += "  [" + strings.ToUpper(st.Match) + "]"
		}

		scale := max(1, min(4, size/256))
		for scale > 1 {
			lw, lh := trimLabelSize(label, scale)
			if lw+8 <= rect.Dx() && lh+8 <= rect.Dy() {
				break
			}
			scale--
		}
		lw, lh := trimLabelSize(label, scale)
		if lw+4 > rect.Dx() {
			label = strings.ToUpper(st.Name)
			lw, lh = trimLabelSize(label, scale)
		}
		lx := rect.Min.X + max(borderW+4, (rect.Dx()-lw)/2)
		ly := rect.Min.Y + max(borderW+2, (rect.Dy()-lh)/2)
		if lx+lw > rect.Max.X-borderW {
			lx = max(rect.Min.X+borderW+2, rect.Max.X-borderW-lw)
		}
		if ly+lh > rect.Max.Y-borderW {
			ly = max(rect.Min.Y+borderW+1, rect.Max.Y-borderW-lh)
		}
		trimDrawLabel(img, image.Pt(lx, ly), label, scale, color.RGBA{R: 245, G: 248, B: 252, A: 255}, color.RGBA{R: 16, G: 19, B: 26, A: 255})
	}

	return img, nil
}

func trimFillRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		o := dst.PixOffset(r.Min.X, y)
		for x := 0; x < r.Dx(); x++ {
			dst.Pix[o+4*x+0], dst.Pix[o+4*x+1], dst.Pix[o+4*x+2], dst.Pix[o+4*x+3] = c.R, c.G, c.B, c.A
		}
	}
}

const (
	trimGlyphW   = 3
	trimGlyphH   = 5
	trimGlyphGap = 1
)

var trimGlyphs = map[byte][trimGlyphH]uint8{
	'0': {0b111, 0b101, 0b101, 0b101, 0b111},
	'1': {0b010, 0b110, 0b010, 0b010, 0b111},
	'2': {0b111, 0b001, 0b111, 0b100, 0b111},
	'3': {0b111, 0b001, 0b111, 0b001, 0b111},
	'4': {0b101, 0b101, 0b111, 0b001, 0b001},
	'5': {0b111, 0b100, 0b111, 0b001, 0b111},
	'6': {0b111, 0b100, 0b111, 0b101, 0b111},
	'7': {0b111, 0b001, 0b010, 0b010, 0b010},
	'8': {0b111, 0b101, 0b111, 0b101, 0b111},
	'9': {0b111, 0b101, 0b111, 0b001, 0b111},
	'A': {0b010, 0b101, 0b111, 0b101, 0b101},
	'B': {0b110, 0b101, 0b110, 0b101, 0b110},
	'C': {0b011, 0b100, 0b100, 0b100, 0b011},
	'D': {0b110, 0b101, 0b101, 0b101, 0b110},
	'E': {0b111, 0b100, 0b110, 0b100, 0b111},
	'F': {0b111, 0b100, 0b110, 0b100, 0b100},
	'G': {0b011, 0b100, 0b101, 0b101, 0b011},
	'H': {0b101, 0b101, 0b111, 0b101, 0b101},
	'I': {0b111, 0b010, 0b010, 0b010, 0b111},
	'J': {0b001, 0b001, 0b001, 0b101, 0b010},
	'K': {0b101, 0b101, 0b110, 0b101, 0b101},
	'L': {0b100, 0b100, 0b100, 0b100, 0b111},
	'M': {0b101, 0b111, 0b111, 0b101, 0b101},
	'N': {0b111, 0b101, 0b101, 0b101, 0b101},
	'O': {0b010, 0b101, 0b101, 0b101, 0b010},
	'P': {0b110, 0b101, 0b110, 0b100, 0b100},
	'Q': {0b010, 0b101, 0b101, 0b111, 0b011},
	'R': {0b110, 0b101, 0b110, 0b101, 0b101},
	'S': {0b011, 0b100, 0b010, 0b001, 0b110},
	'T': {0b111, 0b010, 0b010, 0b010, 0b010},
	'U': {0b101, 0b101, 0b101, 0b101, 0b111},
	'V': {0b101, 0b101, 0b101, 0b101, 0b010},
	'W': {0b101, 0b101, 0b111, 0b111, 0b101},
	'X': {0b101, 0b101, 0b010, 0b101, 0b101},
	'Y': {0b101, 0b101, 0b010, 0b010, 0b010},
	'Z': {0b111, 0b001, 0b010, 0b100, 0b111},
	'-': {0b000, 0b000, 0b111, 0b000, 0b000},
	'_': {0b000, 0b000, 0b000, 0b000, 0b111},
	':': {0b000, 0b010, 0b000, 0b010, 0b000},
	'.': {0b000, 0b000, 0b000, 0b000, 0b010},
	',': {0b000, 0b000, 0b000, 0b010, 0b100},
	'/': {0b001, 0b001, 0b010, 0b100, 0b100},
	'+': {0b000, 0b010, 0b111, 0b010, 0b000},
	'*': {0b101, 0b010, 0b111, 0b010, 0b101},
	'[': {0b110, 0b100, 0b100, 0b100, 0b110},
	']': {0b011, 0b001, 0b001, 0b001, 0b011},
	' ': {0b000, 0b000, 0b000, 0b000, 0b000},
}

func trimLabelSize(s string, scale int) (int, int) {
	if len(s) == 0 || scale <= 0 {
		return 0, 0
	}
	pad := max(2, scale*2)
	w := (len(s)*trimGlyphW+(len(s)-1)*trimGlyphGap)*scale + 2*pad
	h := trimGlyphH*scale + 2*pad
	return w, h
}

func trimDrawLabel(dst *image.RGBA, at image.Point, s string, scale int, fg, bg color.RGBA) {
	if len(s) == 0 || scale <= 0 {
		return
	}
	w, h := trimLabelSize(s, scale)
	pad := max(2, scale*2)
	trimFillRect(dst, image.Rect(at.X, at.Y, at.X+w, at.Y+h), bg)
	x := at.X + pad
	y := at.Y + pad
	for i := range len(s) {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		g := trimGlyphs[ch]
		for row := range trimGlyphH {
			for col := range trimGlyphW {
				if g[row]&(1<<(trimGlyphW-1-col)) == 0 {
					continue
				}
				trimFillRect(dst, image.Rect(x+col*scale, y+row*scale, x+(col+1)*scale, y+(row+1)*scale), fg)
			}
		}
		x += (trimGlyphW + trimGlyphGap) * scale
	}
}

// trimPart is one visible mesh part a trim-sheet mapping rewrites, with its source mesh at rest pose and the matrix taking it to world space.
type trimPart struct {
	d         *scenemodel.Drawable
	pi        int
	nodeName  string
	partLabel string
	matName   string
	src       render3d.Mesh
	srcWM     math3d.Mat4
}

// collectTrimParts returns the visible mesh parts of b, or of objectID and its descendants when non-empty, with skinned parts posed at rest.
func collectTrimParts(b *scenemodel.Built, objectID string) ([]trimPart, error) {
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return nil, fmt.Errorf("unknown object id %q", objectID)
		}
	}
	scenelod.HydrateMaterialNames(b)

	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var refs []trimPart
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		nodeName := d.Object
		if d.Node.Name != "" {
			nodeName = d.Node.Name
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			partLabel := nodeName
			if len(d.Parts) > 1 {
				partLabel = fmt.Sprintf("%s[%d]", nodeName, pi)
			}
			src, srcWM := p.Mesh, wm
			if scenecore2.PartSkinned(d, p) {
				srcWM = math3d.Mat4Identity()
				if !d.Skin.WorldSpace {
					jm, ok := jms[d.Skin]
					if !ok {
						jm = scenecore2.SkinRestJointMatrices(d.Skin)
						jms[d.Skin] = jm
					}
					src = scenecore2.CloneMesh(p.Mesh)
					for v, pos := range src.Positions {
						src.Positions[v] = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
					}
				}
			}
			refs = append(refs, trimPart{
				d:         d,
				pi:        pi,
				nodeName:  nodeName,
				partLabel: partLabel,
				matName:   p.Material.Name,
				src:       src,
				srcWM:     srcWM,
			})
		}
	}
	if len(refs) == 0 {
		return nil, errors.New("no visible mesh parts to map")
	}
	return refs, nil
}

// trimPlanarCharts clusters adjacent coplanar triangles into charts deterministically (largest seed first), returning each chart's triangles and area-weighted normal.
func trimPlanarCharts(tri [][3]int, normals [][3]float64, areas []float64, edges map[[2]int][]int) (chartTris [][]int, chartNormals [][3]float64) {
	triCount := len(tri)
	cosCoplanar := math.Cos(trimCoplanarAngleDeg * math.Pi / 180.0)
	order := make([]int, triCount)
	for t := range order {
		order[t] = t
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if c := cmp.Compare(areas[b], areas[a]); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})

	triChart := make([]int, triCount)
	for t := range triChart {
		triChart[t] = -1
	}
	queue := make([]int, 0, triCount)
	for _, seed := range order {
		if triChart[seed] >= 0 {
			continue
		}
		ci := len(chartTris)
		triChart[seed] = ci
		tris := []int{seed}
		w0 := max(areas[seed], 1e-12)
		sumN := sceneuvproject.UvScale3(normals[seed], w0)
		avgN := sceneuvproject.UvNorm3(sumN, [3]float64{0, 1, 0})

		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for k := range 3 {
				a, bIdx := tri[cur][k], tri[cur][(k+1)%3]
				e := [2]int{min(a, bIdx), max(a, bIdx)}
				for _, nb := range edges[e] {
					if nb == cur || triChart[nb] >= 0 {
						continue
					}
					if areas[nb] > 1e-18 {
						if sceneuvproject.UvDot3(normals[nb], avgN) < cosCoplanar || sceneuvproject.UvDot3(normals[nb], normals[cur]) < cosCoplanar {
							continue
						}
					}
					triChart[nb] = ci
					tris = append(tris, nb)
					queue = append(queue, nb)
					if areas[nb] > 1e-18 {
						sumN = sceneuvproject.UvAdd3(sumN, sceneuvproject.UvScale3(normals[nb], areas[nb]))
						avgN = sceneuvproject.UvNorm3(sumN, avgN)
					}
				}
			}
		}
		chartTris = append(chartTris, tris)
		chartNormals = append(chartNormals, avgN)
	}
	return chartTris, chartNormals
}

// trimExistingCornerUVs returns p's current UV at every triangle corner, so triangles a mapping leaves alone keep their UVs.
func trimExistingCornerUVs(p *scenemodel.Part, src render3d.Mesh, triCount int) [][2]float64 {
	indexed := len(src.Indices) >= 3
	cornerUV := make([][2]float64, triCount*3)
	if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
		return cornerUV
	}
	for t := range triCount {
		for k := range 3 {
			vi := t*3 + k
			if indexed {
				vi = int(src.Indices[vi])
			}
			if vi < len(p.Mesh.UVs) {
				cornerUV[t*3+k] = [2]float64{float64(p.Mesh.UVs[vi].X), float64(p.Mesh.UVs[vi].Y)}
			}
		}
	}
	return cornerUV
}

// writeUV replaces the part's mesh with one carrying cornerUV, splitting vertices between triangle groups, carrying vertex colours, skin and morph targets along and regenerating tangents.
func (ref trimPart) writeUV(cornerUV [][2]float64, triGroup []int) error {
	p := &ref.d.Parts[ref.pi]
	outMesh, srcIdx, _ := sceneuvproject.ApplyProjectedUV(p.Mesh, cornerUV, triGroup)
	p.Mesh = outMesh
	if srcIdx != nil {
		p.VertexColors = scenemesh.ExpandVec4(p.VertexColors, srcIdx, len(ref.src.Positions))
		if p.Skin != nil {
			p.Skin = scenemesh.ExpandSkin(p.Skin, srcIdx)
		}
		if targets := ref.d.MorphTargets(ref.pi); len(targets) > 0 {
			expanded := sceneuvproject.ExpandMorphTargets(targets, srcIdx, len(ref.src.Positions))
			if err := ref.d.SetMorphTargets(ref.pi, expanded); err != nil {
				return fmt.Errorf("%s part %d morph targets: %w", ref.d.Object, ref.pi, err)
			}
		}
	}
	if err := sceneuvpack.RegeneratePartTangents(&p.Mesh); err != nil {
		return fmt.Errorf("%s part %d tangents: %w", ref.d.Object, ref.pi, err)
	}
	return nil
}
