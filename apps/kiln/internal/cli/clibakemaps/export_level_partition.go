package clibakemaps

import (
	"bytes"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/worldpartition"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// PartitionPreviewWidth is the width in pixels of the <name>.partition.png a partitioned NSGo Game level gets.
const PartitionPreviewWidth = 768

// ParseCellBudget reads -cell-budget: a byte count such as 48MiB, or empty for none.
func ParseCellBudget(s string) (int64, error) {
	if strings.TrimSpace(s) == "" {
		return 0, nil
	}
	n, err := project.ParseByteSize(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("-cell-budget %q: want a size such as 48MiB", s)
	}
	return n, nil
}

// PartitionLevel streams the NSGo Game level among files, the output of ExportLevel for the level name: it measures every prototype .glb the scene places, its bounds and the GPU memory kiln check -max-vram-mb estimates for it, partitions <name>.scene.yaml with worldpartition.Apply, kiln hlod's proxies in the far grid, and adds <name>.partition.png, the preview around spec's source or the level's middle. It returns the files with the scene rewritten and the preview's name.
func PartitionLevel(files []authormeshislands.DestructExportFile, name string, spec worldpartition.Spec, budget int64) ([]authormeshislands.DestructExportFile, *worldpartition.Report, string, error) {
	sceneName := name + ".scene.yaml"
	si := -1
	data := map[string][]byte{}
	for i, f := range files {
		data[f.Name] = f.Data
		if f.Name == sceneName {
			si = i
		}
	}
	if si < 0 {
		return nil, nil, "", fmt.Errorf("-partition: the level has no %s", sceneName)
	}
	doc, err := sceneformat.ParseWith(files[si].Data, sceneformat.ParseOptions{File: sceneName})
	if err != nil {
		return nil, nil, "", fmt.Errorf("-partition: %w", err)
	}
	models := map[string]worldpartition.Model{}
	for li := range doc.Layers {
		var ferr error
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if o.Model == "" || ferr != nil {
				return ferr == nil
			}
			if _, done := models[o.Model]; done {
				return true
			}
			glb, ok := data[o.Model]
			if !ok || path.Ext(o.Model) != ".glb" {
				return true
			}
			m, err := measureLevelModel(glb, o.Model)
			if err != nil {
				ferr = fmt.Errorf("-partition: %s: %w", o.Model, err)
				return false
			}
			models[o.Model] = m
			return true
		})
		if ferr != nil {
			return nil, nil, "", ferr
		}
	}
	rep, err := worldpartition.Apply(doc, worldpartition.Options{Spec: spec, Models: models, FarGroups: []string{sceneperf.HLODGroup}, CellBudget: budget, Resolver: levelFiles(data)})
	if err != nil {
		return nil, nil, "", err
	}
	out, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, "", fmt.Errorf("-partition: encode %s: %w", sceneName, err)
	}
	src := rep.Middle()
	if spec.Source != nil {
		src = *spec.Source
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, rep.Preview(src, PartitionPreviewWidth)); err != nil {
		return nil, nil, "", err
	}
	preview := name + ".partition.png"
	files = append([]authormeshislands.DestructExportFile(nil), files...)
	files[si].Data = out
	files = append(files, authormeshislands.DestructExportFile{Name: preview, Data: buf.Bytes()})
	return files, rep, preview, nil
}

// measureLevelModel is a prototype's bounds about its origin, as the scene builder places it, and authorglb.MeasureGLBBudget's estimate, which kiln check -max-vram-mb holds a model to, of the GPU memory its geometry and mipmapped textures take.
func measureLevelModel(glb []byte, file string) (worldpartition.Model, error) {
	budget, err := authorglb.MeasureGLBBudget(glb)
	if err != nil {
		return worldpartition.Model{}, err
	}
	sc, err := LoadGLBBytes(glb, strings.TrimSuffix(path.Base(file), ".glb"))
	if err != nil {
		return worldpartition.Model{}, err
	}
	m := worldpartition.Model{VRAMBytes: budget.TotalVRAMBytes}
	if box, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
		m.Min = [3]float64{float64(box.Min.X), float64(box.Min.Y), float64(box.Min.Z)}
		m.Max = [3]float64{float64(box.Max.X), float64(box.Max.Y), float64(box.Max.Z)}
	}
	return m, nil
}

// PrintPartition writes rep as kiln export -level nsgo -partition and kiln partition -engine nsgo print it: the grids, the cells with their objects and memory, what stays loaded and the peak.
func PrintPartition(w io.Writer, rep *worldpartition.Report, preview string) {
	p := rep.Partition
	fmt.Fprintf(w, "partition: %g m cells, load %d, unload %d", p.CellSize, p.LoadRadius, p.UnloadRadius)
	for _, g := range p.Grids {
		fmt.Fprintf(w, "; %s grid %g m, load %d, unload %d", g.Name, g.CellSize, g.LoadRadius, g.UnloadRadius)
	}
	fmt.Fprintln(w)
	for _, c := range rep.Cells {
		fmt.Fprintf(w, "  %s cell (%d, %d): %d object(s), %d model(s), ~%s\n", c.Grid, c.X, c.Z, c.Objects, c.Models, assetgraph.FormatBytes(c.VRAMBytes))
	}
	fmt.Fprintf(w, "  always loaded: %d object(s), %d model(s), ~%s\n", rep.AlwaysLoaded.Objects, rep.AlwaysLoaded.Models, assetgraph.FormatBytes(rep.AlwaysLoaded.VRAMBytes))
	fmt.Fprintf(w, "  peak: ~%s with %d cell(s) loaded around (%g, %g)\n", assetgraph.FormatBytes(rep.Peak.VRAMBytes), rep.Peak.Cells, rep.Peak.At[0], rep.Peak.At[1])
	fmt.Fprintf(w, "  preview: %s\n", preview)
}

// levelFiles are the exported level's files by name, which NSGo Game's partitioner reads the models from as game release reads the project's.
type levelFiles map[string][]byte

// ReadFile returns file name, as sceneformat.FileResolver does.
func (f levelFiles) ReadFile(name string) ([]byte, error) {
	if data, ok := f[name]; ok {
		return data, nil
	}
	return nil, fmt.Errorf("%s: %w", name, fs.ErrNotExist)
}
