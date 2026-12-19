package cliuv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gsplat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var GsplatCommand = &cliassemble2.Command{
	Name:    "gsplat",
	Args:    "<splats.ply|.splat>",
	Summary: "Report, crop, clean, reorient, recentre and decimate a 3D Gaussian splat cloud (INRIA .ply or antimatter15 .splat), write it back as either, or turn it into a vertex-coloured .glb mesh",
	Define:  defineGsplat,
}

type gsplatRemoved struct {
	Cropped     int `json:"cropped,omitempty"`
	Transparent int `json:"transparent,omitempty"`
	Large       int `json:"large,omitempty"`
	Isolated    int `json:"isolated,omitempty"`
	Decimated   int `json:"decimated,omitempty"`
}

type GsplatResult struct {
	clicore.JSONResult
	Input   string        `json:"input"`
	Before  gsplat.Stats  `json:"before"`
	After   *gsplat.Stats `json:"after,omitempty"`
	Removed gsplatRemoved `json:"removed"`
	// Offset is what -center added to every position.
	Offset *[3]float64        `json:"offset,omitempty"`
	Output string             `json:"output,omitempty"`
	Mesh   string             `json:"mesh,omitempty"`
	MeshOf *gsplat.MeshReport `json:"meshReport,omitempty"`
}

func defineGsplat(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, meshOut, up, crop string
		center, asJSON         bool
		minOpacity, maxScale   float64
		outliers, meshIso      float64
		target, meshRes        int
	)
	fs.StringVar(&out, "o", "", "write the cleaned cloud to this `file`: .ply (INRIA layout, every spherical harmonic kept) or .splat (antimatter15, base colour only)")
	fs.StringVar(&meshOut, "mesh", "", "also turn the cleaned cloud into a closed, vertex-coloured mesh `file.glb` by marching cubes over the splats' summed density")
	fs.IntVar(&meshRes, "mesh-res", gsplat.DefaultMeshResolution, fmt.Sprintf("density grid `cells` along the cloud's longest side for -mesh, %d to %d", gsplat.MinMeshResolution, gsplat.MaxMeshResolution))
	fs.Float64Var(&meshIso, "mesh-iso", gsplat.DefaultMeshIso, "summed opacity `level` the -mesh surface is drawn at; lower it to close gaps, raise it to shed haze")
	fs.StringVar(&up, "up", "", "the cloud's up `axis`, turned to +Y with its splats and spherical harmonics: y, -y (COLMAP and most 3DGS captures), z, -z, x or -x")
	fs.StringVar(&crop, "crop", "", "keep splats whose centres lie in the box `minX,minY,minZ,maxX,maxY,maxZ`, in the frame -up gives and before -center")
	fs.Float64Var(&minOpacity, "min-opacity", 0, "drop splats of opacity below this `value`, 0 to 1")
	fs.Float64Var(&maxScale, "max-scale", 0, "drop splats whose largest axis exceeds this `factor` times the median splat's (0 keeps all)")
	fs.Float64Var(&outliers, "outliers", 0, fmt.Sprintf("drop isolated splats whose mean distance to their %d nearest neighbours is more than this many standard `deviations` above the cloud's mean (0 keeps all; 2 is typical)", gsplat.OutlierNeighbours))
	fs.IntVar(&target, "target", 0, "decimate to at most this many `splats`, keeping those of greatest opacity times volume (0 keeps all)")
	fs.BoolVar(&center, "center", false, "move the per-axis median of the splat centres to the origin, last")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("gsplat takes one .ply or .splat file, got %d arguments", len(args))
		}
		in := args[0]
		if !gsplat.IsSplatFile(in) {
			return clicore.Usagef("gsplat reads a .ply or .splat file, got %q", in)
		}
		if out != "" {
			if !gsplat.IsSplatFile(out) {
				return clicore.Usagef("-o %q must end with .ply or .splat", out)
			}
			if absIn, err := filepath.Abs(in); err == nil {
				if absOut, err := filepath.Abs(out); err == nil && absOut == absIn {
					return clicore.Usagef("-o %q would overwrite the input; name another file", out)
				}
			}
		}
		if meshOut != "" && !strings.EqualFold(filepath.Ext(meshOut), ".glb") {
			return clicore.Usagef("-mesh %q must end with .glb", meshOut)
		}
		if up != "" && !slices.Contains(gsplat.Ups, up) {
			return clicore.Usagef("-up must be one of %s, got %q", strings.Join(gsplat.Ups, ", "), up)
		}
		var lo, hi [3]float64
		if crop != "" {
			v, err := clispatial.ParseFloatList(crop)
			if err != nil || len(v) != 6 {
				return clicore.Usagef("-crop takes six numbers minX,minY,minZ,maxX,maxY,maxZ, got %q", crop)
			}
			for k := range 3 {
				lo[k], hi[k] = v[k], v[3+k]
				if !(lo[k] <= hi[k]) {
					return clicore.Usagef("-crop minimum %v exceeds maximum %v on axis %d", lo[k], hi[k], k)
				}
			}
		}
		if math.IsNaN(minOpacity) || minOpacity < 0 || minOpacity > 1 {
			return clicore.Usagef("-min-opacity must be 0 to 1, got %v", minOpacity)
		}
		if math.IsNaN(maxScale) || math.IsInf(maxScale, 0) || maxScale < 0 || (maxScale > 0 && maxScale < 1) {
			return clicore.Usagef("-max-scale must be 0 or a factor of at least 1, got %v", maxScale)
		}
		if math.IsNaN(outliers) || math.IsInf(outliers, 0) || outliers < 0 {
			return clicore.Usagef("-outliers must be 0 or a positive number of standard deviations, got %v", outliers)
		}
		if target < 0 {
			return clicore.Usagef("-target must be 0 or a positive splat count, got %d", target)
		}
		if meshRes < gsplat.MinMeshResolution || meshRes > gsplat.MaxMeshResolution {
			return clicore.Usagef("-mesh-res must be %d to %d, got %d", gsplat.MinMeshResolution, gsplat.MaxMeshResolution, meshRes)
		}
		if math.IsNaN(meshIso) || math.IsInf(meshIso, 0) || meshIso <= 0 {
			return clicore.Usagef("-mesh-iso must be positive, got %v", meshIso)
		}

		doc := GsplatResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "gsplat"}, Input: in}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		c, err := gsplat.Load(in)
		if err != nil {
			return fail(err)
		}
		doc.Before = c.Stats()
		changed := false
		if up != "" && up != "y" {
			if err := c.Orient(up); err != nil {
				return fail(err)
			}
			changed = true
		}
		if crop != "" {
			doc.Removed.Cropped = c.Crop(lo, hi)
			changed = true
		}
		if minOpacity > 0 {
			doc.Removed.Transparent = c.DropTransparent(minOpacity)
			changed = true
		}
		if maxScale > 0 {
			doc.Removed.Large = c.DropLarge(maxScale)
			changed = true
		}
		if outliers > 0 {
			doc.Removed.Isolated = c.DropIsolated(outliers)
			changed = true
		}
		if target > 0 {
			if doc.Removed.Decimated, err = c.Decimate(target); err != nil {
				return fail(err)
			}
			changed = true
		}
		if center {
			off := c.Center()
			doc.Offset = &off
			changed = true
		}
		if changed {
			st := c.Stats()
			doc.After = &st
		}
		if len(c.Splats) == 0 {
			return fail(fmt.Errorf("no splats are left of %d", doc.Before.Splats))
		}
		if out != "" {
			if err := gsplat.Save(out, c); err != nil {
				return fail(err)
			}
			doc.Output = out
		}
		if meshOut != "" {
			b, rep, err := c.Mesh(gsplat.MeshOptions{Resolution: meshRes, Iso: meshIso})
			doc.MeshOf = &rep
			if err != nil {
				return fail(err)
			}
			glb, _, err := sceneexportglb.ExportGLB(b, nil)
			if err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(meshOut, glb); err != nil {
				return fail(err)
			}
			doc.Mesh = meshOut
		}
		if !asJSON {
			w := a.Stdout
			st := doc.Before
			fmt.Fprintf(w, "%s: %d splats, degree %d, bounds %s .. %s, median %s, opacity mean %.3f median %.3f, largest axis median %.4g p99 %.4g\n", in, st.Splats, st.SHDegree, fmtVec3(st.Min), fmtVec3(st.Max), fmtVec3(st.Median), st.OpacityMean, st.OpacityMedian, st.ScaleMedian, st.ScaleP99)
			r := doc.Removed
			if changed {
				fmt.Fprintf(w, "removed %d cropped, %d transparent, %d large, %d isolated, %d decimated\n", r.Cropped, r.Transparent, r.Large, r.Isolated, r.Decimated)
				st = *doc.After
				fmt.Fprintf(w, "left %d splats, bounds %s .. %s, median %s\n", st.Splats, fmtVec3(st.Min), fmtVec3(st.Max), fmtVec3(st.Median))
			}
			if doc.Output != "" {
				fmt.Fprintf(w, "wrote %s\n", doc.Output)
			}
			if m := doc.MeshOf; m != nil && doc.Mesh != "" {
				fmt.Fprintf(w, "wrote %s (%d vertices, %d triangles, %dx%dx%d grid of %.4g)\n", doc.Mesh, m.Vertices, m.Triangles, m.Grid[0], m.Grid[1], m.Grid[2], m.Voxel)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
