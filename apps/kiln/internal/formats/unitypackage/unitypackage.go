// Package unitypackage writes and reads Unity's .unitypackage archives: a gzip-compressed tar holding, for every asset and every folder above it, a directory named after its guid with `asset` (the file's bytes, left out for a folder), `asset.meta` and `pathname`, the asset's `Assets/...` path. The layout is what Unity's own exporter writes (AssetDatabase.ExportPackage) and what its importer and the asset store tools read; Unity documents no more of it. Output depends only on the assets: entries are sorted by guid, tar headers carry no time, owner or host, and the gzip header no name or time.
package unitypackage

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Asset is one file or folder of a package.
type Asset struct {
	// Path is the asset's slash-separated project path, under Assets/.
	Path string
	// Data is the file's bytes; a folder has none.
	Data []byte
	// Meta is the asset's .meta; empty takes the one Meta generates under the guid GUID derives from Path.
	Meta []byte
	// Folder marks a folder asset.
	Folder bool
}

var guidLine = regexp.MustCompile(`(?m)^guid:\s*([0-9a-fA-F]{32})\s*$`)

// MetaGUID is the guid a .meta names, lower case, and whether it names one.
func MetaGUID(meta []byte) (string, bool) {
	m := guidLine.FindSubmatch(meta)
	if m == nil {
		return "", false
	}
	return strings.ToLower(string(m[1])), true
}

// GUID is the guid of an asset that has no .meta of its own, derived from its project path alone, so re-exporting a changed file under the same path updates the asset a project already holds instead of adding a second one, and every Kiln package shares the guid of a folder such as Assets/Kiln.
func GUID(assetPath string) string {
	sum := md5.Sum([]byte("kiln-unitypackage\x00" + assetPath))
	return hex.EncodeToString(sum[:])
}

// CheckRoot reports whether root is a project folder assets can be placed in: a clean slash-separated path under Assets/.
func CheckRoot(root string) error {
	if err := checkPath(root); err != nil {
		return fmt.Errorf("unity root %q: %w", root, err)
	}
	return nil
}

func checkPath(p string) error {
	if !strings.HasPrefix(p, "Assets/") || strings.Contains(p, `\`) || path.Clean(p) != p {
		return errors.New("want a clean slash-separated path under Assets/")
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("want a clean slash-separated path under Assets/")
		}
	}
	return nil
}

// FromDir reads the files named, slash-separated relative to dir, as assets under root, each with the .meta beside it on disk when there is one. Names ending in .meta are taken as the .meta of their asset, never as assets of their own.
func FromDir(dir, root string, files []string) ([]Asset, error) {
	return FromFiles(root, dirSources(dir, files))
}

func dirSources(dir string, files []string) []Source {
	var out []Source
	for _, f := range files {
		out = append(out, Source{File: filepath.Join(dir, filepath.FromSlash(f)), Path: f})
	}
	return out
}

// Source is a file on disk to pack as the asset at Path, slash-separated relative to the package's root, which need not be where the file lies relative to the others: an editor script Kiln writes beside its sidecar goes in an Editor folder of the package.
type Source struct {
	File, Path string
}

// FromFiles reads the sources as assets under root, each with the .meta beside its file on disk when there is one. A source whose Path ends in .meta is taken as the .meta of its asset, never as an asset of its own, and a Path given twice is read once.
func FromFiles(root string, sources []Source) ([]Asset, error) {
	var out []Asset
	seen := map[string]bool{}
	for _, s := range sources {
		if strings.HasSuffix(s.Path, ".meta") || seen[s.Path] {
			continue
		}
		seen[s.Path] = true
		data, err := os.ReadFile(s.File)
		if err != nil {
			return nil, err
		}
		meta, err := os.ReadFile(s.File + ".meta")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		out = append(out, Asset{Path: root + "/" + s.Path, Data: data, Meta: meta})
	}
	return out, nil
}

type entry struct {
	guid string
	Asset
}

// Encode packs assets, with a folder asset for every folder above them that is not among them, into a .unitypackage.
func Encode(assets []Asset) ([]byte, error) {
	byPath := map[string]*entry{}
	var entries []*entry
	add := func(a Asset) error {
		if err := checkPath(a.Path); err != nil {
			return fmt.Errorf("unitypackage: asset %q: %w", a.Path, err)
		}
		if byPath[a.Path] != nil {
			return fmt.Errorf("unitypackage: asset %q given twice", a.Path)
		}
		if len(a.Meta) == 0 {
			a.Meta = Meta(a.Path, GUID(a.Path), a.Folder)
		}
		guid, ok := MetaGUID(a.Meta)
		if !ok {
			return fmt.Errorf("unitypackage: the .meta of %q names no guid", a.Path)
		}
		e := &entry{guid: guid, Asset: a}
		byPath[a.Path] = e
		entries = append(entries, e)
		return nil
	}
	for _, a := range assets {
		if err := add(a); err != nil {
			return nil, err
		}
	}
	for _, e := range slices.Clone(entries) {
		for dir := path.Dir(e.Path); dir != "Assets"; dir = path.Dir(dir) {
			if f := byPath[dir]; f != nil {
				if !f.Folder {
					return nil, fmt.Errorf("unitypackage: %q is a file and the folder of %q", dir, e.Path)
				}
				continue
			}
			if err := add(Asset{Path: dir, Folder: true}); err != nil {
				return nil, err
			}
		}
	}
	slices.SortFunc(entries, func(a, b *entry) int { return strings.Compare(a.guid, b.guid) })
	for i := 1; i < len(entries); i++ {
		if entries[i].guid == entries[i-1].guid {
			return nil, fmt.Errorf("unitypackage: %q and %q share the guid %s", entries[i-1].Path, entries[i].Path, entries[i].guid)
		}
	}

	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(zw)
	header := func(name string, mode int64, size int, typ byte) error {
		return tw.WriteHeader(&tar.Header{Typeflag: typ, Name: name, Mode: mode, Size: int64(size), ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR})
	}
	file := func(name string, data []byte) error {
		if err := header(name, 0o644, len(data), tar.TypeReg); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	for _, e := range entries {
		if err := header(e.guid+"/", 0o755, 0, tar.TypeDir); err != nil {
			return nil, err
		}
		if !e.Folder {
			if err := file(e.guid+"/asset", e.Data); err != nil {
				return nil, err
			}
		}
		if err := file(e.guid+"/asset.meta", e.Meta); err != nil {
			return nil, err
		}
		if err := file(e.guid+"/pathname", []byte(e.Path)); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Decode reads the assets of a .unitypackage, sorted by path; a guid directory without an `asset` is a folder.
func Decode(r io.Reader) ([]Asset, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("unitypackage: %w", err)
	}
	byGUID := map[string]*Asset{}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("unitypackage: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		guid, name, ok := strings.Cut(strings.TrimPrefix(h.Name, "./"), "/")
		if !ok {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, fmt.Errorf("unitypackage: %w", err)
		}
		a := byGUID[guid]
		if a == nil {
			a = &Asset{Folder: true}
			byGUID[guid] = a
		}
		switch name {
		case "asset":
			a.Data, a.Folder = data, false
		case "asset.meta":
			a.Meta = data
		case "pathname":
			// Some Unity versions follow the path with a second line; the path is the first.
			p, _, _ := strings.Cut(string(data), "\n")
			a.Path = strings.TrimRight(p, "\r")
		}
	}
	var out []Asset
	for guid, a := range byGUID {
		if a.Path == "" {
			return nil, fmt.Errorf("unitypackage: %s has no pathname", guid)
		}
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b Asset) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// Pack writes the files named, slash-separated relative to dir, as assets under root (see FromDir) into the .unitypackage file, through a temporary file renamed into place.
func Pack(file, dir, root string, files []string) error {
	return PackFiles(file, root, dirSources(dir, files))
}

// PackFiles writes the sources as assets under root (see FromFiles) into the .unitypackage file, through a temporary file renamed into place.
func PackFiles(file, root string, sources []Source) error {
	if err := CheckRoot(root); err != nil {
		return err
	}
	assets, err := FromFiles(root, sources)
	if err != nil {
		return err
	}
	data, err := Encode(assets)
	if err != nil {
		return err
	}
	if d := filepath.Dir(file); d != "" {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "."+filepath.Base(file)+".tmp*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
