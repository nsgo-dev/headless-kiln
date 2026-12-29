package cliuv

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/worldpartition"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

var PartitionCommand = &cliassemble2.Command{
	Name:    "partition",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Partition a level into 2D (XZ) or 3D (XYZ) spatial grid chunks with Forsyth vertex-cache optimization and a chunks.json streaming manifest, or with -engine nsgo into an NSGo Game level streamed by World Partition cells",
	Define:  definePartition,
}

type PartitionResult struct {
	clicore.JSONResult
	Input    string `json:"input"`
	OutDir   string `json:"outDir,omitempty"`
	Manifest string `json:"manifest,omitempty"`
	sceneperf.PartitionManifest
	// Engine is -engine; with nsgo, Files are the level's files in OutDir and Partition how NSGo Game streams it.
	Engine    string                 `json:"engine"`
	Files     []string               `json:"files,omitempty"`
	Partition *worldpartition.Report `json:"partition,omitempty"`
}

func definePartition(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir    string
		chunkSize float64
		modeStr   string
		engine    string
		stream    string
		budgetStr string
		asJSON    bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for chunk_*.glb files and chunks.json (default out/<name>-chunks)")
	fs.Float64Var(&chunkSize, "chunk-size", sceneperf.DefaultPartitionChunkSize, "world-space edge `length` of each spatial grid cell")
	fs.StringVar(&modeStr, "mode", string(sceneperf.PartitionMode2D), "spatial grid `mode`: 2d (XZ) or 3d (XYZ)")
	fs.StringVar(&engine, "engine", "kiln", "`engine`: kiln (chunk_*.glb files and chunks.json) or nsgo (the scene as an NSGo Game level, as kiln export -level nsgo -partition writes it, with -chunk-size as the cell size, in -out-dir, default out/<name>-partition)")
	fs.StringVar(&stream, "stream", "", "-engine nsgo: comma-separated streaming `options` after the cell size, as -partition of kiln export -level nsgo takes them: load=N,unload=N,far=<size>|0,farload=N,farunload=N,max=N,always=group:<g>|id:<glob>|layer:<layer>,source=<x>:<z>")
	fs.StringVar(&budgetStr, "cell-budget", "", "-engine nsgo: warn of a cell whose models need more than this estimated GPU `size`, such as 48MiB")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("partition takes one level model or scene file, got %d arguments", len(args))
		}
		if chunkSize <= 0 || math.IsNaN(chunkSize) || math.IsInf(chunkSize, 0) {
			return clicore.Usagef("-chunk-size must be positive and finite, got %v", chunkSize)
		}
		mode, err := sceneperf.ParsePartitionMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		var (
			spec   worldpartition.Spec
			budget int64
		)
		switch engine {
		case "kiln":
			if stream != "" || budgetStr != "" {
				return clicore.Usagef("-stream and -cell-budget need -engine nsgo")
			}
		case "nsgo":
			if mode != sceneperf.PartitionMode2D {
				return clicore.Usagef("-engine nsgo partitions the XZ plane, so it takes no -mode 3d")
			}
			opts := strconv.FormatFloat(chunkSize, 'g', -1, 64)
			if stream != "" {
				opts += "," + stream
			}
			if spec, err = worldpartition.ParseSpec(opts); err != nil {
				return clicore.Usagef("-stream %v", err)
			}
			if budget, err = clibakemaps.ParseCellBudget(budgetStr); err != nil {
				return clicore.Usagef("%v", err)
			}
		default:
			return clicore.Usagef("-engine %q: want kiln or nsgo", engine)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if strings.TrimSpace(outDir) == "" {
			outDir = filepath.Join("out", stem+"-chunks")
			if engine == "nsgo" {
				outDir = filepath.Join("out", stem+"-partition")
			}
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc := PartitionResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "partition", Diagnostics: ds},
			Input:      inPath,
			OutDir:     outDir,
			Engine:     engine,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if engine == "nsgo" {
			return partitionNSGo(a, &doc, sc, stem, spec, budget, asJSON)
		}

		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(sc.Built).Dropped(inPath, "partition", "partition the static level and keep the models that move as files of their own")...)
		doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(sc, inPath, "partition")...)
		chunks, manifest, err := sceneperf.PartitionBuilt(sc.Built, sceneperf.PartitionOptions{
			ChunkSize: chunkSize,
			Mode:      mode,
		})
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		for i, ch := range chunks {
			dest := filepath.Join(outDir, ch.Info.File)
			glbBytes, _, err := sceneexportglb.ExportGLB(ch.Built, nil)
			if err != nil {
				return fmt.Errorf("partition export %s: %w", ch.Info.ID, err)
			}
			if err := WriteBytesAtomic(dest, glbBytes); err != nil {
				return err
			}
			manifest.Chunks[i].Bytes = len(glbBytes)
		}

		manifestPath := filepath.Join(outDir, "chunks.json")
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return err
		}
		if err := WriteBytesAtomic(manifestPath, buf.Bytes()); err != nil {
			return err
		}

		doc.Manifest = manifestPath
		doc.PartitionManifest = manifest
		if !asJSON {
			for _, ch := range manifest.Chunks {
				fmt.Fprintf(a.Stdout, "%s (%d tris, %d verts, %d draw calls, %d neighbors, %d bytes)\n",
					filepath.Join(outDir, ch.File), ch.Triangles, ch.Vertices, ch.DrawCalls, len(ch.Neighbors), ch.Bytes)
			}
			fmt.Fprintf(a.Stdout, "partitioned %d chunk(s) (%s, size %.4g, %d tris) -> %s\n",
				manifest.ChunkCount, manifest.Mode, manifest.ChunkSize, manifest.TotalTriangles, manifestPath)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// partitionNSGo is partition -engine nsgo: sc as the NSGo Game level kiln export -level nsgo -partition writes, its prototypes and scene in doc.OutDir.
func partitionNSGo(a *cliassemble2.App, doc *PartitionResult, sc *sceneclothedit1.Scene, name string, spec worldpartition.Spec, budget int64, asJSON bool) error {
	files, rep, err := authormeshislands.ExportLevel(sc, authormeshislands.LevelOptions{Name: name, Engines: []string{"nsgo"}})
	if err != nil {
		return fmt.Errorf("partition: %w", err)
	}
	files, part, preview, err := clibakemaps.PartitionLevel(files, name, spec, budget)
	if err != nil {
		return fmt.Errorf("partition: %w", err)
	}
	if err := os.MkdirAll(doc.OutDir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := WriteBytesAtomic(filepath.Join(doc.OutDir, f.Name), f.Data); err != nil {
			return err
		}
		doc.Files = append(doc.Files, f.Name)
	}
	for _, d := range part.Diagnostics {
		d.File = doc.Input
		doc.Diagnostics = append(doc.Diagnostics, d)
	}
	doc.Partition = part
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s: %d prototype(s), %d instance(s) -> %s\n", doc.OutDir, len(rep.Prototypes), rep.Instances, name+".scene.yaml")
		clibakemaps.PrintPartition(a.Stdout, part, preview)
	}
	return a.Finish(asJSON, doc, &doc.JSONResult)
}
