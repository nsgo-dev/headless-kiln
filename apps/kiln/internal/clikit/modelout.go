package clikit

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// MeshFormatExts lists the extensions of the mesh files kiln writes, for the text of an -o flag; MeshFormat names their formats.
const MeshFormatExts = ".glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz"

// MeshFormat returns the mesh format the extension of path names: glb, obj, stl, ply, 3mf, step (from .step or .stp), fbx, dae, usda, usdc or usdz.
func MeshFormat(path string) (string, bool) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".glb", ".obj", ".stl", ".ply", ".3mf", ".step", ".fbx", ".dae", ".usda", ".usdc", ".usdz":
		return ext[1:], true
	case ".stp":
		return "step", true
	}
	return "", false
}

// ModelOut is the -o file of a tool that makes .glb bytes: the tool writes GLB, and Save turns that into the format the -o extension names.
type ModelOut struct {
	// GLB is the path the tool writes its .glb to: the -o file itself when it is a .glb, else a temporary file that Close removes.
	GLB string
	// Path is the -o file.
	Path string
	// Sidecars are the files Save wrote beside Path, such as an .obj's material library.
	Sidecars []string

	dir    string
	export func(glb, out string) ([]string, []diag.Diagnostic, error)
}

// ModelOut returns where a tool that makes .glb bytes writes them for -o path; an empty path, from a tool that writes only when asked, stays empty. A path that names no mesh format kiln writes is a usage error. The caller closes the result, and calls Save once the tool has written its GLB.
func (a *IO) ModelOut(path string) (*ModelOut, error) {
	format, ok := MeshFormat(path)
	switch {
	case format == "glb" || path == "":
		return &ModelOut{GLB: path, Path: path}, nil
	case a.ExportModel == nil:
		return nil, Usagef("-o %q must end with .glb", path)
	case !ok:
		return nil, Usagef("-o %q must end with %s", path, MeshFormatExts)
	}
	dir, err := os.MkdirTemp("", "kiln-model-")
	if err != nil {
		return nil, err
	}
	return &ModelOut{GLB: filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+".glb"), Path: path, dir: dir, export: a.ExportModel}, nil
}

// Save writes m.Path from the .glb the tool wrote, when they are not the same file, adding to r what the format leaves out.
func (m *ModelOut) Save(r *Result) error {
	if m.export == nil {
		return nil
	}
	sidecars, ds, err := m.export(m.GLB, m.Path)
	if err != nil {
		return err
	}
	m.Sidecars = sidecars
	for i := range r.Diagnostics {
		if r.Diagnostics[i].File == m.GLB {
			r.Diagnostics[i].File = m.Path
		}
	}
	r.Diagnostics = append(r.Diagnostics, ds...)
	diag.Sort(r.Diagnostics)
	return nil
}

// Close removes the temporary .glb, if there is one.
func (m *ModelOut) Close() {
	if m.dir != "" {
		os.RemoveAll(m.dir)
	}
}

// NeedGLB is a usage error when -o path is not a .glb, for a tool whose result only a .glb holds: why says what that is.
func NeedGLB(path, why string) error {
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		return nil
	}
	return Usagef("-o %q must end with .glb: %s", path, why)
}
