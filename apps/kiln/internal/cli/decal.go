package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneobject"
)

// decalCommand projects a surface-conforming subdivided UV0 mesh decal onto a curved 3D mesh.
var decalCommand = &command{
	name:    "decal",
	args:    "<target>",
	summary: "Project a surface-conforming mesh decal onto a curved 3D mesh",
	define:  defineDecal,
}

type decalResult struct {
	result
	Target    string `json:"target"`
	DecalOnly bool   `json:"decalOnly,omitempty"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	Meshes    int    `json:"meshes,omitempty"`
	Materials int    `json:"materials,omitempty"`
	sceneobject.DecalReport
}

func defineDecal(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		out       string
		posStr    string
		dirStr    string
		alignNorm bool
		sizeStr   string
		rotDeg    float64
		subdiv    int
		offset    float64
		depth     float64
		texPath   string
		colorHex  string
		name      string
		decalOnly bool
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.StringVar(&posStr, "pos", "", "projector origin `x,y,z` in world metres (default: in front of target +Z)")
	fs.StringVar(&dirStr, "dir", "", "projection direction `dx,dy,dz` (default: auto-aimed from -pos toward target center)")
	fs.BoolVar(&alignNorm, "normal", false, "align projection direction to the negated target surface normal at the center hit point")
	fs.StringVar(&sizeStr, "size", "0.5,0.5", "decal dimensions `w,h` in metres (or single `s` for square)")
	fs.Float64Var(&rotDeg, "rot", 0, "roll angle in `degrees` counter-clockwise around the projection axis")
	fs.IntVar(&subdiv, "subdiv", sceneobject.DefaultDecalSubdiv, fmt.Sprintf("grid subdivision `N` producing an NxN quad grid (1-%d)", sceneobject.MaxDecalSubdiv))
	fs.Float64Var(&offset, "offset", sceneobject.DefaultDecalOffset, "surface lift along the interpolated target normal in `metres` to prevent Z-fighting")
	fs.Float64Var(&depth, "depth", 0, "maximum distance in `metres` from the hit plane before clipping overhang (0 = auto max(w,h))")
	fs.StringVar(&texPath, "texture", "", "PNG or JPEG decal sticker texture `file` (uses alpha blend)")
	fs.StringVar(&colorHex, "color", "", "sRGB decal base color `#rrggbb` or `#rrggbbaa`")
	fs.StringVar(&name, "name", "decal", "node and material `name` for the decal part")
	fs.BoolVar(&decalOnly, "decal-only", false, "export only the conformed decal mesh without the target mesh")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("decal takes one target mesh file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("decal requires -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}
		if subdiv < 1 || subdiv > sceneobject.MaxDecalSubdiv {
			return usagef("-subdiv must be between 1 and %d, got %d", sceneobject.MaxDecalSubdiv, subdiv)
		}
		if math.IsNaN(rotDeg) || math.IsInf(rotDeg, 0) {
			return usagef("-rot must be finite, got %v", rotDeg)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return usagef("-depth must be finite and >= 0, got %v", depth)
		}

		sizeWH, err := parseDecalSize(sizeStr)
		if err != nil {
			return usagef("-size: %v", err)
		}

		opts := sceneobject.DecalOptions{
			Name:        strings.TrimSpace(name),
			AlignNormal: alignNorm,
			Size:        sizeWH,
			RotDeg:      rotDeg,
			Subdiv:      subdiv,
			Offset:      offset,
			OffsetSet:   true,
			Depth:       depth,
			TexturePath: strings.TrimSpace(texPath),
			ColorHex:    strings.TrimSpace(colorHex),
			DecalOnly:   decalOnly,
		}

		if strings.TrimSpace(posStr) != "" {
			pos, err := parseVec3CSV(posStr)
			if err != nil {
				return usagef("-pos: %v", err)
			}
			opts.Pos = pos
			opts.HasPos = true
		}
		if strings.TrimSpace(dirStr) != "" {
			dir, err := parseVec3CSV(dirStr)
			if err != nil {
				return usagef("-dir: %v", err)
			}
			if dir[0]*dir[0]+dir[1]*dir[1]+dir[2]*dir[2] < 1e-24 {
				return usagef("-dir must be non-zero")
			}
			opts.Dir = dir
			opts.HasDir = true
		}
		if opts.ColorHex != "" {
			if _, _, _, _, _, err := scenelod.ParseHexColorRGBA(opts.ColorHex); err != nil {
				return usagef("-color: %v", err)
			}
		}

		targetPath := args[0]
		targetScene, ds, _, err := loadBakeInput(targetPath)
		if err != nil {
			return err
		}

		doc := decalResult{
			result: result{
				Version:     jsonVersion,
				Command:     "decal",
				Diagnostics: ds,
			},
			Target:    targetPath,
			DecalOnly: decalOnly,
		}
		if diag.HasErrors(ds) {
			return a.finishReport(asJSON, &doc, &doc.result, nil)
		}

		outScene, rep, err := sceneobject.ProjectMeshDecal(targetScene, opts)
		if err != nil {
			return err
		}

		glbBytes, expReport, err := sceneexportglb.ExportGLB(outScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc.DecalReport = rep
		doc.File = out
		doc.Bytes = len(glbBytes)
		doc.Meshes = expReport.Meshes
		doc.Materials = expReport.Materials

		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "projected decal %q onto %s: %d/%d grid hits, %d triangles (%.1f%% coverage) -> %s (%d bytes)\n",
				rep.Name, targetPath, rep.HitVertices, rep.TotalVertices, rep.Triangles, rep.Coverage*100, out, len(glbBytes))
		})
	}
}

func parseVec3CSV(s string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z, got %q", s)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("invalid coordinate %q", strings.TrimSpace(p))
		}
		out[i] = v
	}
	return out, nil
}

func parseDecalSize(s string) ([2]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return [2]float64{}, fmt.Errorf("want positive width,height or size, got %q", s)
		}
		return [2]float64{v, v}, nil
	}
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("want width,height, got %q", s)
	}
	w, errW := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	h, errH := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errW != nil || errH != nil || math.IsNaN(w) || math.IsInf(w, 0) || math.IsNaN(h) || math.IsInf(h, 0) || w <= 0 || h <= 0 {
		return [2]float64{}, fmt.Errorf("want positive finite width,height, got %q", s)
	}
	return [2]float64{w, h}, nil
}
