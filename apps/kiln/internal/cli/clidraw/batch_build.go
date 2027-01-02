package clidraw

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// maxBuildVariants bounds the variants one build job expands into.
const maxBuildVariants = authoruv.MaxBuildVariants

// seedList is a build job's seeds: one integer, a list of them, or an inclusive range written "a..b".
type seedList = authoruv.SeedList

// buildUnit is one variant of a build job: the file it builds, where to, and with which params, seed and flags.
type buildUnit struct {
	// job is the index of the job in the batch file, jobName its name and name the variant's.
	job     int
	jobName string
	name    string
	variant string
	path    string
	out     string
	params  map[string]float64
	seed    *int64
	flags   []string
	// err is why the job did not expand into variants; the unit stands for the whole job.
	err error
}

// buildManifestDoc is the file a batch with build jobs writes: every output built, with the params and seed it was built with and its content hash, in job and variant order. It holds no timings and writes paths with forward slashes, so the same batch writes the same manifest.
type BuildManifestDoc struct {
	Version int                 `json:"version"`
	Batch   string              `json:"batch"`
	GOARCH  string              `json:"goarch"`
	Outputs []buildManifestItem `json:"outputs"`
}

type buildManifestItem struct {
	Job     string             `json:"job"`
	Variant string             `json:"variant,omitempty"`
	Build   string             `json:"build"`
	File    string             `json:"file"`
	Params  map[string]float64 `json:"params,omitempty"`
	Seed    *int64             `json:"seed,omitempty"`
	SHA256  string             `json:"sha256"`
}

// buildJobKeys are the keys a build job takes; the render keys do not apply to it.
var buildJobKeys = []string{"name", "build", "o", "params", "matrix", "seed", "seeds", "flags"}

// buildOnlyKeys are the keys only a build job takes.
var buildOnlyKeys = []string{"params", "matrix", "seeds", "flags"}

// reservedBuildFlags are the flags a build job sets itself, which its flags may not.
var reservedBuildFlags = []string{"o", "json", "param", "seed"}

var outPlaceholderRE = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandBuildJob expands the build job jb, the idx-th of the batch, into its variants: the cartesian product of its matrix, by param name in sorted order with the first outermost, and then its seeds innermost. keys are the keys the job sets in the batch file.
func expandBuildJob(idx int, jb batchJob, keys []string, resolvePath func(string) string) ([]buildUnit, error) {
	for _, k := range keys {
		if !slices.Contains(buildJobKeys, k) {
			return nil, fmt.Errorf("%s does not apply to a build job, which takes %s", k, strings.Join(buildJobKeys, ", "))
		}
	}
	path := resolvePath(jb.Build)
	kind, define := cliassemble2.ModelBuilder(path)
	if define == nil {
		return nil, fmt.Errorf("build takes a *.sculpt.yaml, *.assembly.yaml or *.cad.yaml file, got %q", jb.Build)
	}
	if jb.Seed != nil && len(jb.Seeds) > 0 {
		return nil, errors.New("seed and seeds cannot be used together")
	}
	if kind == "cad" && (jb.Seed != nil || len(jb.Seeds) > 0) {
		return nil, errors.New("a *.cad.yaml file has no seed; vary its params with matrix")
	}
	for _, f := range jb.Flags {
		name, _, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
		if strings.HasPrefix(f, "-") && slices.Contains(reservedBuildFlags, name) {
			return nil, fmt.Errorf("flags: -%s is set by the job itself; use o, params, matrix, seed or seeds", name)
		}
	}
	matrixNames := slices.Sorted(maps.Keys(jb.Matrix))
	for _, k := range matrixNames {
		if len(jb.Matrix[k]) == 0 {
			return nil, fmt.Errorf("matrix.%s lists no values", k)
		}
		if _, fixed := jb.Params[k]; fixed {
			return nil, fmt.Errorf("%s is in both params and matrix", k)
		}
	}
	seeds := []*int64{jb.Seed}
	if len(jb.Seeds) > 0 {
		seeds = make([]*int64, len(jb.Seeds))
		for i := range jb.Seeds {
			seeds[i] = &jb.Seeds[i]
		}
	}
	total := len(seeds)
	for _, k := range matrixNames {
		total *= len(jb.Matrix[k])
		if total > maxBuildVariants {
			return nil, fmt.Errorf("the job expands into more than %d variants", maxBuildVariants)
		}
	}

	name := strings.TrimSpace(jb.Name)
	if name == "" {
		name = clicore.SanitizeFilePart(modelStem(path))
	}
	units := make([]buildUnit, 0, total)
	for i := range total {
		params := maps.Clone(jb.Params)
		if params == nil && len(matrixNames) > 0 {
			params = map[string]float64{}
		}
		var parts []string
		rest := i / len(seeds)
		for m := len(matrixNames) - 1; m >= 0; m-- {
			vals := jb.Matrix[matrixNames[m]]
			params[matrixNames[m]] = vals[rest%len(vals)]
			rest /= len(vals)
		}
		for _, k := range matrixNames {
			parts = append(parts, k+clispatial.Num(params[k]))
		}
		seed := seeds[i%len(seeds)]
		if len(jb.Seeds) > 0 {
			parts = append(parts, "seed"+strconv.FormatInt(*seed, 10))
		}
		u := buildUnit{job: idx, jobName: name, name: name, path: path, params: params, seed: seed, flags: jb.Flags}
		if total > 1 {
			u.variant = strings.Join(parts, "_")
			u.name = name + "_" + u.variant
		}
		out, err := buildOutput(jb.Out, name, i, u)
		if err != nil {
			return nil, err
		}
		u.out = out
		units = append(units, u)
	}
	return units, nil
}

// buildOutput is where the i-th variant u of a job named name writes: out with {name}, {variant}, {i}, {seed} and {<param>} replaced, or, without placeholders, out (default out/<name>.glb) with _<variant> before its extension when the job has several variants.
func buildOutput(out, name string, i int, u buildUnit) (string, error) {
	out = strings.TrimSpace(out)
	if out == "" {
		out = filepath.Join("out", name+".glb")
	}
	if !strings.Contains(out, "{") {
		if u.variant == "" {
			return out, nil
		}
		ext := filepath.Ext(out)
		return strings.TrimSuffix(out, ext) + "_" + u.variant + ext, nil
	}
	var bad error
	res := outPlaceholderRE.ReplaceAllStringFunc(out, func(m string) string {
		key := m[1 : len(m)-1]
		switch key {
		case "name":
			return name
		case "variant":
			return u.variant
		case "i":
			return strconv.Itoa(i)
		case "seed":
			if u.seed != nil {
				return strconv.FormatInt(*u.seed, 10)
			}
		default:
			if v, ok := u.params[key]; ok {
				return clispatial.Num(v)
			}
		}
		if bad == nil {
			bad = fmt.Errorf("o: the job sets no %s for {%s}", key, key)
		}
		return m
	})
	return res, bad
}

// modelStem is path's file name without its directory, its .yaml or .yml extension and its format suffix.
func modelStem(path string) string {
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".yaml"), ".yml")
	for _, suf := range []string{".sculpt", ".assembly", ".cad"} {
		stem = strings.TrimSuffix(stem, suf)
	}
	return stem
}

// runBuildUnit builds u with its file's build command, as running that command with -o, -json, -param, -seed and the job's flags would.
func runBuildUnit(u buildUnit) (batchJobResult, error) {
	res := batchJobResult{Name: u.name, jobName: u.jobName, Build: u.path, Variant: u.variant, File: u.out, Seed: u.seed, Params: u.params}
	if u.err != nil {
		return res, u.err
	}
	kind, define := cliassemble2.ModelBuilder(u.path)
	var out bytes.Buffer
	fs := flag.NewFlagSet("kiln "+kind, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	exec := define(&cliassemble2.App{Stdin: bytes.NewReader(nil), Stdout: &out, Stderr: io.Discard}, fs)
	vars := clicore.ModelVars{Params: u.params}
	if u.seed != nil {
		vars.Seed = clicore.SeedFlag{V: *u.seed, InternalSet: true}
	}
	args := append(append([]string{"-o", u.out, "-json"}, vars.Args()...), u.flags...)
	if err := fs.Parse(args); err != nil {
		return res, fmt.Errorf("flags: %w", err)
	}
	if fs.NArg() > 0 {
		return res, fmt.Errorf("flags: %q is not a flag", fs.Arg(0))
	}
	if err := os.MkdirAll(filepath.Dir(u.out), 0o755); err != nil {
		return res, err
	}
	runErr := exec([]string{u.path})
	var built struct {
		clicore.JSONResult
		Params map[string]float64 `json:"params"`
		Seed   *int64             `json:"seed"`
	}
	if err := json.Unmarshal(out.Bytes(), &built); err != nil {
		if runErr != nil {
			return res, fmt.Errorf("kiln %s %s: %w", kind, u.path, runErr)
		}
		return res, fmt.Errorf("kiln %s %s wrote no report: %w", kind, u.path, err)
	}
	res.ds = built.Diagnostics
	if built.Params != nil {
		res.Params = built.Params
	}
	if kind != "cad" {
		res.Seed = built.Seed
		if res.Seed == nil {
			zero := int64(0)
			res.Seed = &zero
		}
	}
	if runErr != nil || !built.OK {
		for _, d := range built.Diagnostics {
			if d.Severity == diag.Error {
				return res, errors.New(d.String())
			}
		}
		if built.Error != "" {
			return res, errors.New(built.Error)
		}
		return res, fmt.Errorf("kiln %s %s failed: %v", kind, u.path, runErr)
	}
	data, err := os.ReadFile(u.out)
	if err != nil {
		return res, err
	}
	sum := sha256.Sum256(data)
	res.SHA256 = hex.EncodeToString(sum[:])
	return res, nil
}

// writeBuildManifest writes the outputs of the build jobs among jobs to path.
func writeBuildManifest(path, batchPath string, jobs []batchJobResult) error {
	doc := BuildManifestDoc{Version: 1, Batch: filepath.ToSlash(batchPath), GOARCH: runtime.GOARCH, Outputs: []buildManifestItem{}}
	for _, j := range jobs {
		if j.Build == "" || j.Error != "" {
			continue
		}
		doc.Outputs = append(doc.Outputs, buildManifestItem{Job: j.jobName, Variant: j.Variant, Build: filepath.ToSlash(j.Build), File: filepath.ToSlash(j.File), Params: j.Params, Seed: j.Seed, SHA256: j.SHA256})
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := clicore.WriteJSON(&buf, doc); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
