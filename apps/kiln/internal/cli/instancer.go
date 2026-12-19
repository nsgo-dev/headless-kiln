package cli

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

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenespline"
)

var instancerCommand = &command{
	name:    "instancer",
	args:    "[scene.yaml|model.glb]",
	summary: "Batch repeated scene prototypes or procedural scatter points into GPU instanced draw batches, binary instance buffers, and EXT_mesh_gpu_instancing GLB",
	define:  defineInstancer,
}

type instancerResult struct {
	result
	Manifest  string `json:"manifest,omitempty"`
	BinFile   string `json:"binFile,omitempty"`
	BinBytes  int    `json:"binBytes,omitempty"`
	GLTFFile  string `json:"gltfFile,omitempty"`
	GLTFBytes int    `json:"gltfBytes,omitempty"`
	scenespline.InstancerManifest
}

func defineInstancer(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		prototypePath string
		count         int
		areaStr       string
		minDist       float64
		scaleRangeStr string
		yawRandom     bool
		seed          int64
		cluster       int
		cellSize      float64
		outDir        string
		outManifest   string
		writeBin      bool
		layoutStr     string
		gltfOut       string
		assetRoot     string
		asJSON        bool
	)
	fs.StringVar(&prototypePath, "prototype", "", "prototype mesh `file` (.glb, .gltf, .obj, .stl, *.cad.yaml, *.sculpt.yaml) for procedural scatter instancing")
	fs.IntVar(&count, "count", scenespline.DefaultInstancerCount, "target instance count `N` for procedural scatter instancing")
	fs.StringVar(&areaStr, "area", "20,20", "procedural XZ scatter area `W,D` in metres centered at the origin")
	fs.Float64Var(&minDist, "min-dist", 0, "Poisson-disk minimum spacing in `metres` between procedural instances")
	fs.StringVar(&scaleRangeStr, "scale-range", "1,1", "uniform random scale `min,max` (e.g. 0.8,1.3)")
	fs.BoolVar(&yawRandom, "yaw-random", false, "apply random yaw rotation (0-360 deg) around +Y to procedural instances")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for procedural scatter instancing")
	fs.IntVar(&cluster, "cluster", 0, "number of spatial `clusters` for procedural scatter instancing (0 for uniform)")
	fs.Float64Var(&cellSize, "cell-size", scenespline.DefaultInstancerCellSize, "2D (XZ) spatial cell edge `length` in metres (0 disables spatial subdivision)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for instances.json and optional instances.bin (default out/<name>-instances)")
	fs.StringVar(&outManifest, "o", "", "output manifest `.json` file (excludes -out-dir)")
	fs.BoolVar(&writeBin, "bin", false, "pack instance transforms into little-endian float32 instances.bin referenced by instances.json")
	fs.StringVar(&layoutStr, "layout", string(scenespline.InstancerLayoutTRS), "instance transform `layout`: trs (10 float32s) or mat4 (16 float32s column-major)")
	fs.StringVar(&gltfOut, "gltf", "", "output `.glb` file using the EXT_mesh_gpu_instancing extension")
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return usagef("instancer takes at most one scene or model file, got %d arguments", len(args))
		}
		hasInput := len(args) == 1
		hasProto := strings.TrimSpace(prototypePath) != ""
		if !hasInput && !hasProto {
			return usagef("instancer needs a scene/model argument or -prototype <file>")
		}
		if hasInput && hasProto {
			return usagef("pass either a scene/model argument or -prototype, not both")
		}
		if strings.TrimSpace(outDir) != "" && strings.TrimSpace(outManifest) != "" {
			return usagef("-out-dir and -o are mutually exclusive")
		}
		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize < 0 {
			return usagef("-cell-size must be finite and >= 0, got %v", cellSize)
		}
		layout, err := scenespline.ParseInstancerLayout(layoutStr)
		if err != nil {
			return usagef("-layout: %v", err)
		}
		if gltfOut != "" && !strings.EqualFold(filepath.Ext(gltfOut), ".glb") {
			return usagef("-gltf must end in .glb, got %q", gltfOut)
		}

		var (
			res   *scenespline.InstancerResult
			ds    []diag.Diagnostic
			stem  string
			doc   instancerResult
			scErr error
		)

		if hasProto {
			if count <= 0 {
				return usagef("-count must be > 0, got %d", count)
			}
			areaW, areaD, err := parseArea2D(areaStr)
			if err != nil {
				return usagef("-area: %v", err)
			}
			if math.IsNaN(minDist) || math.IsInf(minDist, 0) || minDist < 0 {
				return usagef("-min-dist must be finite and >= 0, got %v", minDist)
			}
			scaleMin, scaleMax, err := parseScaleRange(scaleRangeStr)
			if err != nil {
				return usagef("-scale-range: %v", err)
			}
			if cluster < 0 {
				return usagef("-cluster must be >= 0, got %d", cluster)
			}

			protoScene, pds, pStem, err := loadBakeInput(prototypePath)
			if err != nil && protoScene == nil {
				return err
			}
			ds = pds
			stem = pStem
			doc = instancerResult{
				result: result{Version: jsonVersion, Command: "instancer", Diagnostics: ds},
			}
			if diag.HasErrors(ds) || protoScene == nil || protoScene.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}

			res, scErr = scenespline.BuildInstancerProcedural(scenespline.ProceduralInstancerOptions{
				InstancerOptions: scenespline.InstancerOptions{
					CellSize:   cellSize,
					Layout:     layout,
					Binary:     writeBin,
					BinaryFile: "instances.bin",
					Source:     "procedural",
				},
				PrototypeID:  pStem,
				PrototypeURI: filepath.ToSlash(prototypePath),
				Prototype:    protoScene,
				Count:        count,
				AreaW:        areaW,
				AreaD:        areaD,
				MinDist:      minDist,
				ScaleMin:     scaleMin,
				ScaleMax:     scaleMax,
				YawRandom:    yawRandom,
				Seed:         seed,
				Cluster:      cluster,
			})
		} else {
			inPath := args[0]
			var sc *sceneclothedit1.Scene
			if isMeshModel(inPath) {
				sc, ds, err = loadMeshInput(inPath)
				stem = strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			} else {
				sc, ds, err = sceneclothedit1.Load(inPath, scenecore2.LoadOptions{AssetRoot: assetRoot})
				stem = sceneBase(inPath)
			}
			if err != nil && sc == nil {
				return err
			}
			doc = instancerResult{
				result: result{Version: jsonVersion, Command: "instancer", Diagnostics: ds},
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}

			res, scErr = scenespline.BuildInstancerFromScene(sc, scenespline.InstancerOptions{
				CellSize:   cellSize,
				Layout:     layout,
				Binary:     writeBin,
				BinaryFile: "instances.bin",
				Source:     inPath,
			})
		}
		if scErr != nil {
			return scErr
		}

		manifestPath := outManifest
		if strings.TrimSpace(manifestPath) == "" {
			dir := strings.TrimSpace(outDir)
			if dir == "" {
				if stem == "" {
					stem = "scene"
				}
				dir = filepath.Join("out", stem+"-instances")
			}
			manifestPath = filepath.Join(dir, "instances.json")
		}
		manifestDir := filepath.Dir(manifestPath)
		if err := os.MkdirAll(manifestDir, 0o755); err != nil {
			return err
		}

		if writeBin {
			binPath := filepath.Join(manifestDir, "instances.bin")
			if err := writeBytesAtomic(binPath, res.Bin); err != nil {
				return err
			}
			doc.BinFile = binPath
			doc.BinBytes = len(res.Bin)
		}

		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(res.Manifest); err != nil {
			return err
		}
		if err := writeBytesAtomic(manifestPath, buf.Bytes()); err != nil {
			return err
		}
		doc.Manifest = manifestPath

		if gltfOut != "" {
			glbBytes, err := scenespline.ExportInstancedGLB(res)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(gltfOut), 0o755); err != nil {
				return err
			}
			if err := writeBytesAtomic(gltfOut, glbBytes); err != nil {
				return err
			}
			doc.GLTFFile = gltfOut
			doc.GLTFBytes = len(glbBytes)
		}

		doc.InstancerManifest = res.Manifest
		if !asJSON {
			fmt.Fprintf(a.stdout, "batched %d instance(s) across %d prototype(s) (%d -> %d draw calls, %.2fx reduction) -> %s\n",
				res.Manifest.TotalInstances, res.Manifest.PrototypeCount,
				res.Manifest.BeforeDrawCalls, res.Manifest.AfterDrawCalls,
				res.Manifest.DrawCallReductionRatio, manifestPath)
			if doc.BinFile != "" {
				fmt.Fprintf(a.stdout, "buffer: %s (%d bytes, %s)\n", doc.BinFile, doc.BinBytes, res.Manifest.Layout)
			}
			if doc.GLTFFile != "" {
				fmt.Fprintf(a.stdout, "gltf: %s (%d bytes, EXT_mesh_gpu_instancing)\n", doc.GLTFFile, doc.GLTFBytes)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func parseArea2D(s string) (float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return 0, 0, fmt.Errorf("want positive W,D, got %q", s)
		}
		return v, v, nil
	}
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("want W,D, got %q", s)
	}
	w, errW := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	d, errD := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errW != nil || errD != nil || math.IsNaN(w) || math.IsInf(w, 0) || math.IsNaN(d) || math.IsInf(d, 0) || w <= 0 || d <= 0 {
		return 0, 0, fmt.Errorf("want positive W,D, got %q", s)
	}
	return w, d, nil
}
