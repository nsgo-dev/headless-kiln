package clicore

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// defaultBuildFlags are the flags of kiln cad, sculpt and assemble that say where and what to report, or draw a preview from the finished model, and so leave its .glb as it is; -param and -seed are part of the cache's key.
var defaultBuildFlags = map[string]bool{"o": true, "json": true, "param": true, "seed": true, "preview": true, "preview-by": true, "view": true, "size": true, "fast": true}

// OpenDefaultBuildCache returns the slot of the build that fs's flags ask of kind, one of cad, sculpt and assemble, on the file at path, when it writes the very .glb that render, views, inspect and check -budget build for themselves, so that keeping it saves them the work; nil when a flag changes the model or -o is another format. Call it before the command reads the file.
func OpenDefaultBuildCache(fs *flag.FlagSet, path, kind, out string, vars ModelVars) *BuildCache {
	plain := out == "" || strings.EqualFold(filepath.Ext(out), ".glb")
	fs.Visit(func(f *flag.Flag) {
		plain = plain && (defaultBuildFlags[f.Name] || f.Value.String() == f.DefValue)
	})
	if !plain {
		return nil
	}
	return OpenBuildCache(path, kind, vars.Args())
}

// reportFlags are the flags of kiln check and inspect whose reports the cache keeps: they only choose what is measured. A flag that is not here writes a file, reads one the key does not cover or turns the cache off, and a run with it is never kept.
var reportFlags = map[string]bool{
	"json": true, "full": true, "param": true, "seed": true, "budget": true, "max-tris": true, "max-verts": true, "max-materials": true, "max-draw-calls": true, "max-bones": true, "max-skin-joints": true, "max-file-mb": true, "max-vram-mb": true, "max-influences": true, "max-texture-size": true, "max-texture-mb": true, "max-texel-spread": true,
	"pbr-ranges": true, "require-uv": true, "require-watertight": true, "require-whole-watertight": true, "no-nonmanifold": true, "no-degenerate": true, "require-unit-uv": true, "require-grounded": true, "lightmap-res": true, "min-gutter-px": true, "collider-tolerance": true,
	"measure": true, "contacts": true, "near-gap": true, "section": true, "thickness": true, "min-wall": true, "min-clearance": true, "topology": true, "features": true, "isolate": true, "hide": true,
}

// buildReport is what the cache keeps of a run of kiln check or inspect: all it wrote.
type buildReport struct {
	Schema string `json:"schema"`
	Stdout []byte `json:"stdout"`
	Stderr []byte `json:"stderr,omitempty"`
}

// OpenReportCache returns the slot of what the command name, check or inspect, writes about the model file at path with fs's flags, or nil when a flag rules it out. Call it before the command reads the file.
func OpenReportCache(fs *flag.FlagSet, name, path string, asJSON bool, vars ModelVars) *BuildCache {
	args := append([]string{"json=" + strconv.FormatBool(asJSON)}, vars.Args()...)
	plain := !vars.NoCache
	fs.Visit(func(f *flag.Flag) {
		plain = plain && reportFlags[f.Name]
		if f.Name != "json" && f.Name != "param" && f.Name != "seed" {
			args = append(args, "-"+f.Name+"="+f.Value.String())
		}
	})
	if !plain {
		return nil
	}
	return OpenBuildCache(path, name+" report", args)
}

// LookupReport returns what the slot's run wrote, marking the entry used.
func (c *BuildCache) LookupReport() (stdout, stderr []byte, ok bool) {
	if c == nil {
		return nil, nil, false
	}
	_, metaPath := c.paths()
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, nil, false
	}
	var r buildReport
	if json.Unmarshal(raw, &r) != nil || r.Schema != buildCacheSchema {
		return nil, nil, false
	}
	now := time.Now()
	_ = os.Chtimes(metaPath, now, now)
	return r.Stdout, r.Stderr, true
}

// StoreReport keeps what a run that succeeded wrote, unless a file it read changed meanwhile.
func (c *BuildCache) StoreReport(stdout, stderr []byte) {
	if c == nil || !c.current() {
		return
	}
	raw, err := json.Marshal(buildReport{Schema: buildCacheSchema, Stdout: stdout, Stderr: stderr})
	if err != nil || os.MkdirAll(c.dir, 0o755) != nil {
		return
	}
	_, metaPath := c.paths()
	if mediaexr.WriteFile(metaPath, raw) == nil {
		pruneBuildCache(c.dir, buildCacheMaxBytes)
	}
}

// SculptKept is the SculptOptions.Kept of a build of the sculpt file at path, or nil without a cache: the surfaces of every sculpt under what shapes them, and of what the bake measured on them, which is large, only the last of each file and size.
func SculptKept(path string) func(kind string) scenesculpt.SculptKept {
	abs, err := filepath.Abs(path)
	if err != nil || BuildCacheDir() == "" {
		return nil
	}
	return func(kind string) scenesculpt.SculptKept {
		if kind == "surfaces" {
			return keptByName{"sculpt surfaces"}
		}
		return keptLast{OpenContentCache("sculpt "+kind, abs)}
	}
}

// KeptTiles is the Options.Kept of package scenesurface, or nil without a cache: the tile of each surface under what it is drawn from.
func KeptTiles() scenesculpt.SculptKept {
	if BuildCacheDir() == "" {
		return nil
	}
	return keptByName{"surface tile"}
}

// keptByName keeps things of one kind, each in a slot for its name.
type keptByName struct{ kind string }

func (k keptByName) slot(name string) *BuildCache { return OpenContentCache(k.kind, name) }

func (k keptByName) Kept(name string) ([]byte, bool) { return k.slot(name).Kept(new(string)) }

func (k keptByName) Keep(name string, data []byte) { k.slot(name).Keep(data, name) }

// keptLast keeps one thing in its slot, whatever its name.
type keptLast struct{ slot *BuildCache }

func (k keptLast) Kept(name string) ([]byte, bool) {
	if k.slot == nil {
		return nil, false
	}
	// The name is read first, since what it names may be large.
	_, metaPath := k.slot.paths()
	raw, err := os.ReadFile(metaPath)
	var m keptMeta
	var was string
	if err != nil || json.Unmarshal(raw, &m) != nil || json.Unmarshal(m.Meta, &was) != nil || was != name {
		return nil, false
	}
	return k.slot.Kept(&was)
}

func (k keptLast) Keep(name string, data []byte) { k.slot.Keep(data, name) }
