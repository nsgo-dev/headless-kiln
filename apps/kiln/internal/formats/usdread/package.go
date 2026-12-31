package usdread

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// maxDeflate is the most one deflated byte unpacks to, and maxPacked how many bytes the packages of a stage may take unpacked.
const (
	maxDeflate = 1032
	maxPacked  = 1 << 30
)

// Packages is a file system in which a .usdz package is also the directory of its files, chair.usdz/textures/wood.png being the file textures/wood.png in chair.usdz, whether the package lies in the file system or in another package.
type Packages struct {
	fs.FS
	open map[string]*Packages
	// first is the name of the package's first file, its root layer.
	first string
	// left is how many more bytes packages may take, shared by all of a stage.
	left *int64
}

// NewPackages returns fsys with its packages open to be read.
func NewPackages(fsys fs.FS) *Packages {
	if p, ok := fsys.(*Packages); ok {
		return p
	}
	left := int64(maxPacked)
	return &Packages{FS: fsys, open: map[string]*Packages{}, left: &left}
}

// newPackage opens the package data holds.
func newPackage(data []byte, left *int64) (*Packages, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("usdz: %w", err)
	}
	if len(zr.File) == 0 {
		return nil, errors.New("usdz: the package holds no files")
	}
	// A package stores its files as they are. One a general zip tool packed is still read, but a header's word for a file's size is not taken beyond what its bytes can hold.
	for _, f := range zr.File {
		most := f.CompressedSize64
		if f.Method != zip.Store {
			most = min(most*maxDeflate, maxPacked)
		}
		if f.CompressedSize64 > uint64(len(data)) || f.UncompressedSize64 > most {
			return nil, fmt.Errorf("usdz: %s unpacks to %d bytes, more than its %d can hold; repack the package with usdzip", f.Name, f.UncompressedSize64, f.CompressedSize64)
		}
	}
	return &Packages{FS: zr, open: map[string]*Packages{}, first: zr.File[0].Name, left: left}, nil
}

func isPackage(name string) bool { return strings.EqualFold(path.Ext(name), ".usdz") }

// Open opens name, which may lead into packages.
func (p *Packages) Open(name string) (fs.File, error) {
	for i := 0; i < len(name); i++ {
		if name[i] != '/' || !isPackage(name[:i]) {
			continue
		}
		in, err := p.pkg(name[:i])
		if errors.Is(err, errDirectory) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return in.Open(name[i+1:])
	}
	return p.FS.Open(name)
}

var errDirectory = errors.New("it is a directory")

// pkg returns the package name, a file of p itself.
func (p *Packages) pkg(name string) (*Packages, error) {
	if in := p.open[name]; in != nil {
		return in, nil
	}
	st, err := fs.Stat(p.FS, name)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, errDirectory
	}
	if *p.left -= st.Size(); *p.left < 0 {
		return nil, fmt.Errorf("usdz: the stage's packages take more than %d bytes", int64(maxPacked))
	}
	data, err := fs.ReadFile(p.FS, name)
	if err != nil {
		return nil, err
	}
	in, err := newPackage(data, p.left)
	if err != nil {
		return nil, err
	}
	p.open[name] = in
	return in, nil
}

// root returns the path of the root layer of the package name, which may lie in others.
func (p *Packages) root(name string) (string, error) {
	in, dir := p, ""
	for i := 0; i <= len(name); i++ {
		if i < len(name) && name[i] != '/' || !isPackage(name[len(dir):i]) {
			continue
		}
		next, err := in.pkg(name[len(dir):i])
		if errors.Is(err, errDirectory) {
			continue
		}
		if err != nil {
			return "", err
		}
		in = next
		dir = name[:min(i+1, len(name))]
	}
	switch strings.ToLower(path.Ext(in.first)) {
	case ".usdc", ".usda", ".usd":
	default:
		return "", fmt.Errorf("usdz: its first file %s is not a USD layer", in.first)
	}
	return path.Join(name, in.first), nil
}
