package assets

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"
)

// SidecarName is the file get writes beside each asset.
const SidecarName = "kiln-asset.yaml"

// maxArchiveEntries bounds how many files one archive may hold.
const maxArchiveEntries = 4096

// sourceTimeout bounds each source's part of a search, so one slow library does not hold up the rest.
const sourceTimeout = 60 * time.Second

// Found is a search's results.
type Found struct {
	Assets []Asset
	// Warnings are sources that failed or answered only in part.
	Warnings []string
	// NeedsKey are sources skipped for want of an API key.
	NeedsKey []string
}

// Search runs q on sources concurrently, each under its own timeout, and merges their results: those naming more of the words first, then each source's own order interleaved, up to q.Limit. A source that fails is reported in Warnings while the others still answer; only when every source fails is it an error.
func Search(ctx context.Context, c *Client, sources []Source, q Query) (*Found, error) {
	results := make([][]Asset, len(sources))
	errs := make([]error, len(sources))
	var wg sync.WaitGroup
	for i, s := range sources {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, sourceTimeout)
			defer cancel()
			results[i], errs[i] = s.Search(ctx, c, q)
		})
	}
	wg.Wait()
	found := &Found{}
	var failures []error
	for i, err := range errs {
		name := Name(sources[i])
		var note *ShardNote
		switch {
		case err == nil:
		case AsNeedsKey(err) != nil:
			found.NeedsKey = append(found.NeedsKey, name)
		case errors.As(err, &note):
			found.Warnings = append(found.Warnings, name+": "+err.Error())
		default:
			failures = append(failures, err)
			found.Warnings = append(found.Warnings, name+": "+err.Error())
		}
	}
	if len(failures) > 0 && len(failures)+len(found.NeedsKey) == len(sources) {
		return found, errors.Join(failures...)
	}
	type ranked struct {
		a           Asset
		score, turn int
	}
	var all []ranked
	for _, r := range results {
		for turn, a := range r {
			all = append(all, ranked{a, nameScore(q.Words, a.Name), turn})
		}
	}
	slices.SortStableFunc(all, func(x, y ranked) int {
		if x.score != y.score {
			return y.score - x.score
		}
		return x.turn - y.turn
	})
	for _, r := range all {
		if len(found.Assets) == q.Limit {
			break
		}
		found.Assets = append(found.Assets, r.a)
	}
	return found, nil
}

// FileRecord is one file of a downloaded asset.
type FileRecord struct {
	Path   string `yaml:"path" json:"path"`
	SHA256 string `yaml:"sha256" json:"sha256"`
	Size   int64  `yaml:"size" json:"size"`
}

// Sidecar is kiln-asset.yaml: where an asset came from, under which licence, and the hash of every file, so a later get can check them without the network.
type Sidecar struct {
	Source      string `yaml:"source"`
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Type        Type   `yaml:"type"`
	Page        string `yaml:"page"`
	License     string `yaml:"license"`
	Author      string `yaml:"author,omitempty"`
	Attribution string `yaml:"attribution"`
	Resolution  string `yaml:"resolution,omitempty"`
	Format      string `yaml:"format,omitempty"`
	// Model, Material and HDR name the file to use, relative to the sidecar.
	Model     string       `yaml:"model,omitempty"`
	Material  string       `yaml:"material,omitempty"`
	HDR       string       `yaml:"hdr,omitempty"`
	Downloads []string     `yaml:"downloads"`
	Files     []FileRecord `yaml:"files"`
	Retrieved string       `yaml:"retrieved"`
}

// Staged is a downloaded asset in a staging directory beside its target, waiting for Commit.
type Staged struct {
	Dir       string
	Asset     Asset
	Request   Request
	Downloads []string
	// Files are the staged files, slash-separated and relative to Dir.
	Files []string
	// Model, Material and HDR are what Stage found to use, relative to Dir; the caller may replace Model with a converted file it adds to Files.
	Model, Material, HDR string
}

// Stage downloads the asset id of src into a new staging directory beside target and returns it for the caller to finish and Commit, or Discard on failure. maxBytes caps both the downloaded and the extracted bytes.
func Stage(ctx context.Context, c *Client, src Source, id, target string, r Request, restricted bool, maxBytes int64) (*Staged, error) {
	a, err := src.Info(ctx, c, id)
	if err != nil {
		return nil, err
	}
	if !Permitted(a.License, restricted) {
		if Restricted(a.License) {
			return nil, fmt.Errorf("%s is %s, which forbids commercial use or modified copies; pass -include-nc-nd to download it anyway", a.Ref(), a.License)
		}
		return nil, fmt.Errorf("%s is under %s, not an open licence kiln downloads", a.Ref(), a.License)
	}
	remotes, err := src.Files(ctx, c, a, r)
	if err != nil {
		return nil, err
	}
	var total int64
	for _, rm := range remotes {
		total += rm.Size
	}
	if total > maxBytes {
		return nil, fmt.Errorf("%s at %s is %d bytes: %w of %d bytes; lower -resolution or raise -max-mb", a.Ref(), r.Res, total, ErrTooLarge, maxBytes)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".kiln-asset-*")
	if err != nil {
		return nil, err
	}
	st := &Staged{Dir: stage, Asset: *a, Request: r}
	if err := st.download(ctx, c, remotes, maxBytes); err != nil {
		st.Discard()
		return nil, err
	}
	if p, ok := src.(Preparer); ok {
		added, err := p.Prepare(st.Dir, st.Files)
		if err != nil {
			st.Discard()
			return nil, err
		}
		st.Files = append(st.Files, added...)
	}
	st.find()
	if a.Type == Material {
		if err := st.writeMaterial(); err != nil {
			st.Discard()
			return nil, err
		}
	}
	return st, nil
}

// download fetches remotes in parallel, then copies or extracts each into the staging directory.
func (st *Staged) download(ctx context.Context, c *Client, remotes []Remote, maxBytes int64) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	paths := make([]string, len(remotes))
	errs := make([]error, len(remotes))
	tmp := filepath.Join(st.Dir, ".download")
	for _, rm := range remotes {
		if !rm.Archive {
			if _, err := SafePath(rm.Path); err != nil {
				return err
			}
		}
	}
	var wg sync.WaitGroup
	for i, rm := range remotes {
		wg.Go(func() {
			key := cacheKey(st.Asset.Source, st.Asset.ID, st.Request.Res, st.Request.Format, rm.Path, rm.MD5, redactQuery(rm.URL))
			// A file of stated size may take exactly that; one of unknown size the whole cap, checked in total below.
			budget := maxBytes
			if rm.Size > 0 {
				budget = rm.Size
			}
			paths[i], errs[i] = c.fetch(ctx, key, rm, tmp, &budget)
			if errs[i] != nil {
				cancel()
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	var total int64
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil {
			total += fi.Size()
		}
	}
	if total > maxBytes {
		return fmt.Errorf("%s downloads %d bytes: %w of %d bytes", st.Asset.Ref(), total, ErrTooLarge, maxBytes)
	}
	extracted := maxBytes
	for i, rm := range remotes {
		st.Downloads = append(st.Downloads, redactQuery(rm.URL))
		if rm.Archive {
			names, err := extractZip(paths[i], st.Dir, &extracted)
			if err != nil {
				return fmt.Errorf("%s: %w", redactQuery(rm.URL), err)
			}
			st.Files = append(st.Files, names...)
			continue
		}
		local, _ := SafePath(rm.Path)
		if err := copyFile(paths[i], filepath.Join(st.Dir, local)); err != nil {
			return err
		}
		st.Files = append(st.Files, filepath.ToSlash(filepath.Clean(rm.Path)))
	}
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	slices.Sort(st.Files)
	st.Files = slices.Compact(st.Files)
	return nil
}

// redactQuery drops the query of signed links and of links carrying a key, which expire or are secret; other links keep it.
func redactQuery(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		q := strings.ToLower(u[i:])
		if strings.Contains(q, "x-amz-") || strings.Contains(q, "signature") || strings.Contains(q, "key") || strings.Contains(q, "token") {
			return u[:i]
		}
	}
	return u
}

// extractZip extracts the regular files of the zip at zipPath into dir, refusing any entry whose name would leave dir, links, and more than budget bytes in all.
func extractZip(zipPath, dir string, budget *int64) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	if len(zr.File) > maxArchiveEntries {
		return nil, fmt.Errorf("archive holds %d entries, more than %d", len(zr.File), maxArchiveEntries)
	}
	var names []string
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") && f.Mode().IsDir() {
			continue
		}
		local, err := SafePath(f.Name)
		if err != nil {
			return nil, fmt.Errorf("archive entry: %w", err)
		}
		if !f.Mode().IsRegular() {
			return nil, fmt.Errorf("archive entry %q is not a regular file", f.Name)
		}
		dst := filepath.Join(dir, local)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			rc.Close()
			return nil, err
		}
		n, err := io.Copy(out, io.LimitReader(rc, *budget+1))
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		if n > *budget {
			return nil, fmt.Errorf("archive expands past the size cap: %w", ErrTooLarge)
		}
		*budget -= n
		names = append(names, filepath.ToSlash(local))
	}
	return names, nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// find picks the model, HDR panorama or material maps among the staged files.
func (st *Staged) find() {
	byExt := func(exts ...string) string {
		for _, ext := range exts {
			for _, f := range st.Files {
				if strings.EqualFold(filepath.Ext(f), ext) && !strings.Contains(f, "/") {
					return f
				}
			}
			for _, f := range st.Files {
				if strings.EqualFold(filepath.Ext(f), ext) {
					return f
				}
			}
		}
		return ""
	}
	switch st.Asset.Type {
	case Model:
		st.Model = byExt(".glb", ".gltf", ".obj", ".stl", ".fbx")
	case HDRI:
		st.HDR = byExt(".hdr", ".exr")
	}
}

// mapKinds are the file name markers of each texture map, Poly Haven's and ambientCG's.
var mapKinds = []struct{ kind, marker string }{
	{"color", "_diff_"}, {"color", "_color."},
	{"normal", "_nor_gl_"}, {"normal", "_normalgl."},
	{"orm", "_arm_"},
	{"roughness", "_rough_"}, {"roughness", "_roughness."},
	{"metallic", "_metal_"}, {"metallic", "_metalness."},
}

// Maps returns the texture maps among files by kind: color, normal, orm, roughness and metallic.
func Maps(files []string) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			continue
		}
		name := strings.ToLower(filepath.Base(f))
		for _, k := range mapKinds {
			if _, ok := out[k.kind]; !ok && strings.Contains(name, k.marker) {
				out[k.kind] = f
			}
		}
	}
	return out
}

// writeMaterial writes <id>.material.yaml naming the maps, relative to its own directory as kiln texture writes them.
func (st *Staged) writeMaterial() error {
	m := Maps(st.Files)
	if m["color"] == "" {
		return fmt.Errorf("%s has no color map among %s", st.Asset.Ref(), strings.Join(st.Files, ", "))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\ntype: material\nversion: 1\nname: %q\nbaseColor: '#ffffff'\ntexture: %q\n", st.Asset.Attribution, st.Asset.Name, m["color"])
	if m["normal"] != "" {
		fmt.Fprintf(&b, "normalMap:\n  texture: %q\n  scale: 1\n", m["normal"])
	}
	b.WriteString("roughness: 1\n")
	switch {
	case m["orm"] != "":
		fmt.Fprintf(&b, "metallic: 1\normMap: %q\n", m["orm"])
	case m["metallic"] != "":
		fmt.Fprintf(&b, "metallic: 1\nmetallicMap: %q\n", m["metallic"])
	}
	if m["orm"] == "" && m["roughness"] != "" {
		fmt.Fprintf(&b, "roughnessMap: %q\n", m["roughness"])
	}
	b.WriteString("repeat: true\n")
	name := st.Asset.ID + ".material.yaml"
	if err := os.WriteFile(filepath.Join(st.Dir, name), []byte(b.String()), 0o644); err != nil {
		return err
	}
	st.Material = name
	st.Files = append(st.Files, name)
	return nil
}

// Discard removes the staging directory.
func (st *Staged) Discard() { os.RemoveAll(st.Dir) }

// Commit hashes the staged files, moves each into target (replacing files of the same name, leaving others) and writes the sidecar last, so a get interrupted before it leaves no sidecar claiming files that are not there.
func (st *Staged) Commit(target string, now time.Time) (*Sidecar, error) {
	defer st.Discard()
	sc := &Sidecar{
		Source: st.Asset.Source, ID: st.Asset.ID, Name: st.Asset.Name, Type: st.Asset.Type,
		Page: st.Asset.Page, License: st.Asset.License, Author: st.Asset.Author, Attribution: st.Asset.Attribution,
		Resolution: st.Request.Res, Model: st.Model, Material: st.Material, HDR: st.HDR,
		Downloads: st.Downloads, Retrieved: now.UTC().Format(time.RFC3339),
	}
	if st.Asset.Type == Model {
		sc.Format = st.Request.Format
	}
	slices.Sort(st.Files)
	for _, f := range slices.Compact(st.Files) {
		sum, n, err := FileSHA256(filepath.Join(st.Dir, filepath.FromSlash(f)))
		if err != nil {
			return nil, err
		}
		sc.Files = append(sc.Files, FileRecord{Path: f, SHA256: sum, Size: n})
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return nil, err
	}
	for _, f := range sc.Files {
		local := filepath.FromSlash(f.Path)
		dst := filepath.Join(target, local)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(filepath.Join(st.Dir, local), dst); err != nil {
			return nil, err
		}
	}
	var buf strings.Builder
	buf.WriteString("# Written by kiln assets get. Re-running get checks every file against its sha256.\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(sc), enc.Close()); err != nil {
		return nil, err
	}
	if err := writeAtomic(filepath.Join(target, SidecarName), []byte(buf.String())); err != nil {
		return nil, err
	}
	return sc, nil
}

// ReadSidecar reads dir's kiln-asset.yaml; it returns nil without error when there is none.
func ReadSidecar(dir string) (*Sidecar, error) {
	data, err := os.ReadFile(filepath.Join(dir, SidecarName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sc Sidecar
	if err := yaml.Unmarshal(data, &sc); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, SidecarName), err)
	}
	return &sc, nil
}

// Verify checks every file the sidecar lists against its size and SHA-256 and returns the paths that are missing or differ.
func (sc *Sidecar) Verify(dir string) ([]string, error) {
	var bad []string
	for _, f := range sc.Files {
		local, err := SafePath(f.Path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", SidecarName, err)
		}
		sum, n, err := FileSHA256(filepath.Join(dir, local))
		if err != nil || n != f.Size || sum != f.SHA256 {
			bad = append(bad, f.Path)
		}
	}
	return bad, nil
}
