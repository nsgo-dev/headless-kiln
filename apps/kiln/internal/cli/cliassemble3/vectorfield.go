package cliassemble3

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/vectorfield"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/vectorfieldnsgo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

var VectorfieldCommand = &cliassemble2.Command{
	Name:    "vectorfield",
	Summary: "Bake a 3D vector field for GPU particles from curl noise, vortices, attractors and wind deflected around a mesh, as Unreal .fga, Unity VFX Graph .vf, an NSGo Game particles3d emitter, raw or slice-atlas volumes",
	Define:  defineVectorfield,
}

func defineVectorfield(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		resStr, boundsStr, windStr, meshPath, formatStr, previewAxis, out string
		fromSmoke                                                         string
		vortices, attractors, repulsors                                   clicore.MultiFlag
		curl                                                              vectorfield.Curl
		falloff, strength, tightness                                      float64
		normalize, asJSON                                                 bool
	)
	fs.StringVar(&resStr, "resolution", "32", "cells `N` along the longest side of the box (the others in proportion), or X,Y,Z; at most 256 a side")
	fs.StringVar(&boundsStr, "bounds", "", "box `minX,minY,minZ,maxX,maxY,maxZ` in metres (default the mesh's bounds grown by a quarter of its longest side and the falloff, else -1,-1,-1,1,1,1)")
	fs.StringVar(&windStr, "wind", "0,0,0", "uniform base velocity `x,y,z` in m/s")
	fs.Float64Var(&curl.Strength, "curl", 0, "curl noise `speed` in m/s, divergence-free; 0 leaves it out")
	fs.Float64Var(&curl.Scale, "curl-scale", 0.5, "size in `metres` of the coarsest curl noise cell")
	fs.IntVar(&curl.Octaves, "octaves", 3, "curl noise `octaves` (1-8), each half the size and speed of the last")
	fs.Int64Var(&curl.Seed, "seed", 1, "curl noise `seed`")
	fs.Var(&vortices, "vortex", "vortex `cx,cy,cz,ax,ay,az,speed,radius`: counterclockwise about the axis seen from its tip, speed m/s at radius metres from it; repeatable")
	fs.Var(&attractors, "attractor", "attractor `cx,cy,cz,speed,radius`: pulls toward the centre at speed m/s at radius metres, less nearer and farther; repeatable")
	fs.Var(&repulsors, "repulsor", "repulsor `cx,cy,cz,speed,radius`: an attractor pushing away; repeatable")
	fs.StringVar(&meshPath, "mesh", "", "obstacle `file` (.glb, .gltf, .obj, .stl or scene): the field flows around it, tangent at its surface and unchanged beyond -falloff, zero inside")
	fs.Float64Var(&falloff, "falloff", 0, "distance in `metres` over which the mesh's deflection fades (default a fifth of the mesh's longest side)")
	fs.StringVar(&fromSmoke, "from-smokesim", "", "bake the velocity of a kiln smokesim -volume `directory` (its first frame) or of one of its velocity files, at its own grid and bounds, instead of sampling sources")
	fs.Float64Var(&strength, "strength", 1, "`factor` multiplying the whole field, or with -normalize its largest speed")
	fs.BoolVar(&normalize, "normalize", false, "scale the field so its largest speed is -strength")
	fs.Float64Var(&tightness, "tightness", vectorfieldnsgo.DefaultTightness, "`rate` in 1/s at which the nsgo output's particles take up the field's velocity: its attractor strength and drag")
	fs.StringVar(&formatStr, "format", "fga,vf,slices-png", "comma-separated `outputs`: "+strings.Join(clispatial.VectorfieldFormats, ", "))
	fs.StringVar(&previewAxis, "preview", "y", "middle slice drawn to preview.png with speed and arrows, across `axis` x, y or z, or none")
	fs.StringVar(&out, "o", "", "output `directory` (default out/vectorfield, or out/<mesh>-vectorfield)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("vectorfield takes no positional arguments, got %d; pass a mesh with -mesh", len(args))
		}
		f := &vectorfield.Field{Curl: curl, Scale: strength}
		var err error
		if f.Wind, err = clispatial.ParseVec3CSV(windStr); err != nil {
			return clicore.Usagef("-wind: %v", err)
		}
		for _, s := range vortices {
			v, err := clispatial.VfNumbers(s, 8)
			if err != nil {
				return clicore.Usagef("-vortex: %v", err)
			}
			f.Vortices = append(f.Vortices, vectorfield.Vortex{Center: vectorfield.Vec(v[0:3]), Axis: vectorfield.Vec(v[3:6]), Strength: v[6], Radius: v[7]})
		}
		for _, l := range []struct {
			list clicore.MultiFlag
			sign float64
		}{{attractors, 1}, {repulsors, -1}} {
			for _, s := range l.list {
				v, err := clispatial.VfNumbers(s, 5)
				if err != nil {
					return clicore.Usagef("-attractor and -repulsor: %v", err)
				}
				f.Attractors = append(f.Attractors, vectorfield.Attractor{Center: vectorfield.Vec(v[0:3]), Strength: l.sign * v[3], Radius: v[4]})
			}
		}
		if fromSmoke != "" {
			var clash []string
			fs.Visit(func(fl *flag.Flag) {
				if slices.Contains([]string{"resolution", "bounds", "wind", "curl", "curl-scale", "octaves", "seed", "vortex", "attractor", "repulsor", "mesh", "falloff"}, fl.Name) {
					clash = append(clash, "-"+fl.Name)
				}
			})
			if len(clash) > 0 {
				return clicore.Usagef("-from-smokesim takes its grid and velocity from the volume, so it cannot be combined with %s", strings.Join(clash, ", "))
			}
		} else if f.Curl.Strength == 0 && len(f.Vortices) == 0 && len(f.Attractors) == 0 && f.Wind == (vectorfield.Vec{}) {
			return clicore.Usagef("nothing to sample: give -curl, -vortex, -attractor, -repulsor, -wind or -from-smokesim")
		}
		if !(strength > 0) || math.IsInf(strength, 0) {
			return clicore.Usagef("-strength must be positive, got %v", strength)
		}
		if !(tightness > 0) || math.IsInf(tightness, 0) {
			return clicore.Usagef("-tightness must be positive, got %v", tightness)
		}
		if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff < 0 {
			return clicore.Usagef("-falloff must be non-negative, got %v", falloff)
		}
		if previewAxis != "none" && !slices.Contains(vectorfield.PreviewAxes, previewAxis) {
			return clicore.Usagef("-preview must be x, y, z or none, got %q", previewAxis)
		}
		var formats []string
		for _, s := range strings.Split(formatStr, ",") {
			s = strings.TrimSpace(s)
			if !slices.Contains(clispatial.VectorfieldFormats, s) {
				return clicore.Usagef("-format takes %s, got %q", strings.Join(clispatial.VectorfieldFormats, ", "), s)
			}
			if !slices.Contains(formats, s) {
				formats = append(formats, s)
			}
		}

		doc := clispatial.VectorfieldResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vectorfield"}}
		var lo, hi vectorfield.Vec
		haveBounds := boundsStr != ""
		if haveBounds {
			b, err := clispatial.VfNumbers(boundsStr, 6)
			if err != nil {
				return clicore.Usagef("-bounds: %v", err)
			}
			lo, hi = vectorfield.Vec(b[0:3]), vectorfield.Vec(b[3:6])
			for i := range 3 {
				if !(hi[i] > lo[i]) {
					return clicore.Usagef("-bounds: max must exceed min on every axis, got %v", boundsStr)
				}
			}
		} else {
			lo, hi = vectorfield.Vec{-1, -1, -1}, vectorfield.Vec{1, 1, 1}
		}

		stem := "vectorfield"
		if meshPath != "" {
			stem = clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(meshPath), filepath.Ext(meshPath)))
			if !clicore.IsMeshModel(meshPath) {
				stem = clicore.SanitizeFilePart(clicore.SceneBase(meshPath))
			}
			stem += "-vectorfield"
			src, ds, err := climesh.LoadMeshInput(meshPath)
			if err != nil && src == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || src == nil || src.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			sdf, err := sceneperf.NewMeshSDF(src.Built)
			if err != nil {
				return err
			}
			doc.Triangles = sdf.Triangles
			longest := max(sdf.Max[0]-sdf.Min[0], sdf.Max[1]-sdf.Min[1], sdf.Max[2]-sdf.Min[2])
			if falloff == 0 {
				falloff = max(longest/5, 1e-3)
			}
			if !haveBounds {
				pad := longest/4 + falloff
				for i := range 3 {
					lo[i], hi[i] = sdf.Min[i]-pad, sdf.Max[i]+pad
				}
			}
			f.Obstacle = &vectorfield.Obstacle{Falloff: falloff, Nearest: sdf.Nearest}
		}
		var g *vectorfield.Grid
		var dims [3]int
		if fromSmoke != "" {
			if g, err = clispatial.LoadSmokeVelocity(fromSmoke); err != nil {
				return err
			}
			dims, lo, hi = g.Dims, g.Min, g.Max
			stem = clicore.SanitizeFilePart(filepath.Base(filepath.Clean(fromSmoke)))
			if st, err := os.Stat(fromSmoke); err == nil && !st.IsDir() {
				stem = clicore.SanitizeFilePart(filepath.Base(filepath.Dir(filepath.Clean(fromSmoke))))
			}
			stem += "-vectorfield"
			if !normalize {
				g.Scale(strength)
			}
		} else {
			if err := f.Validate(); err != nil {
				return clicore.Usagef("%v", err)
			}
			if dims, err = clispatial.ParseVectorfieldResolution(resStr, lo, hi); err != nil {
				return clicore.Usagef("-resolution: %v", err)
			}
			g = vectorfield.Sample(f, dims, lo, hi)
		}
		if out == "" {
			out = filepath.Join("out", stem)
		}

		maxMag := g.MaxMagnitude()
		if normalize && maxMag > 0 {
			g.Scale(strength / maxMag)
			maxMag = g.MaxMagnitude()
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		meta := clispatial.VfMeta{
			Version: 1, Resolution: dims, Bounds: scenecore4.Box{Min: scenecore2.Vec(lo), Max: scenecore2.Vec(hi)},
			Sampling: "cell centres: cell (i, j, k) is at min + (i+0.5, j+0.5, k+0.5) * cellSize", MaxMagnitude: clispatial.Sig6(maxMag),
			Units: "positions in metres, velocities in m/s", Axes: vectorfield.GLTF.Axes,
		}
		for i := range 3 {
			meta.CellSize[i] = clispatial.Sig6((hi[i] - lo[i]) / float64(dims[i]))
		}
		write := func(name string, data []byte) error {
			p := filepath.Join(out, name)
			if err := mediaexr.WriteFile(p, data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
			return nil
		}
		for _, format := range formats {
			o, data, err := clispatial.EncodeVectorfield(g, format, maxMag, tightness)
			if err != nil {
				return err
			}
			if err := write(o.File, data); err != nil {
				return err
			}
			meta.Outputs = append(meta.Outputs, o)
		}
		if previewAxis != "none" {
			img, err := vectorfield.Preview(g, previewAxis, maxMag)
			if err != nil {
				return err
			}
			doc.Preview = filepath.Join(out, "preview.png")
			if err := mediaexr.WritePNG(doc.Preview, img); err != nil {
				return err
			}
		}
		metaBytes, err := json.MarshalIndent(meta, "", "  ")
		if err != nil {
			return err
		}
		doc.Meta = filepath.Join(out, "field.json")
		if err := mediaexr.WriteFile(doc.Meta, append(metaBytes, '\n')); err != nil {
			return err
		}
		doc.Dir, doc.Resolution, doc.Bounds, doc.MaxMagnitude = out, dims, meta.Bounds, meta.MaxMagnitude
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%dx%d cells, max %.4g m/s: %s)\n", out, dims[0], dims[1], dims[2], maxMag, strings.Join(formats, ", "))
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
