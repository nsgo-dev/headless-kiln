package blendtests

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendLinkedLibrariesMatchBlenderGLTF converts a scene made of data linked from two other .blend files, read beside it, and compares it with Blender's glTF export of the scene: every mesh node, the copies of the linked collection and of the collection its library links in turn, the object linked directly and the overridden one, by triangles, world bounds and vertices, and the materials the libraries hold. The object whose library is missing is reported and left out.
func TestConvertBlendLinkedLibrariesMatchBlenderGLTF(t *testing.T) {
	dir := blendTestdata + "linked"
	data, err := os.ReadFile(dir + "/scene_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	dropped := map[string]bool{}
	for _, d := range rep.Dropped {
		if d.Kind != "linked_library" {
			t.Errorf("dropped %+v", d)
		}
		dropped[d.Target] = true
	}
	if !dropped["Ghost"] || !dropped["gone_b52.blend"] || len(dropped) != 2 {
		t.Errorf("dropped %v, want Ghost and its library gone_b52.blend", dropped)
	}
	gotDoc, got := loadGLBParts(t, glb)
	wantData, err := os.ReadFile(dir + "/scene_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	wantDoc, want := loadGLBParts(t, wantData)
	// Blender exported the scene while the missing library was still there.
	delete(want, "Ghost")
	compareGLBParts(t, got, want)
	checkBlendMaterials(t, gotDoc, wantDoc)
}

// TestConvertBlendFilesAboveFolder converts a scene whose image, font and sound are linked by // paths from folders beside its own (testdata/gen/make_linkedup_fixtures.py), as a project with a blend/ and a textures/ folder saves them. Each is read through BlendDir; an image named by the same path without // is not. What is at such a path and does not decode as what it is linked as is reported and none of its bytes embedded, what is not a regular file is refused, and a missing file's report names the path tried. A file system that ends at the .blend's folder reads none of them.
func TestConvertBlendFilesAboveFolder(t *testing.T) {
	data, err := os.ReadFile("../testdata/linkedup_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "blend")
	files := map[string][]byte{"textures/brick.png": brickPNG(t), "fonts/Go-Regular.ttf": goregular.TTF, "sounds/tone.wav": silentWAV()}
	place := func(put func(name, file string) error) {
		t.Helper()
		for name := range files {
			file := filepath.Join(root, filepath.FromSlash(name))
			if err := os.RemoveAll(filepath.Dir(file)); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := put(name, file); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	type result struct {
		glb     []byte
		staged  []sceneimport.StageFile
		images  [][]byte
		text    bool
		dropped []string
	}
	convert := func(above bool) result {
		t.Helper()
		fsys := os.DirFS(dir)
		if above {
			fsys = sceneimport.BlendDir(dir)
		}
		glb, rep, err := sceneimport.ConvertBlend(data, fsys, ".", sceneimport.BlendOptions{})
		if err != nil {
			t.Fatal(err)
		}
		r := result{glb: glb}
		_, _, r.staged = rep.Stage.Docs(1, [3]float64{}, "w.hdr", "s.", map[string]bool{})
		for _, img := range glbImages(t, glb) {
			r.images = append(r.images, img.data)
		}
		_, parts := loadGLBParts(t, glb)
		r.text = len(parts["label"]) > 0
		for _, d := range append(slices.Clone(rep.Dropped), rep.Stage.Dropped...) {
			r.dropped = append(r.dropped, d.Kind+" "+d.Target+": "+d.Detail)
		}
		return r
	}
	reported := func(r result, want string) {
		t.Helper()
		if !slices.ContainsFunc(r.dropped, func(d string) bool { return strings.Contains(d, want) }) {
			t.Errorf("no report of %q in %q", want, r.dropped)
		}
	}
	const (
		unmarked = "texture_file unmarked: ../textures/brick.png was not found (tried brick.png)"
		noSound  = "speaker speaker: the sound //../sounds/tone.wav"
	)
	nothing := func(what string, r result) {
		t.Helper()
		if len(r.images) != 0 || r.text || len(r.staged) != 0 {
			t.Errorf("%s: %d images, text %v and %d staged files, want none", what, len(r.images), r.text, len(r.staged))
		}
		reported(r, "text label: the font //../fonts/Go-Regular.ttf")
		reported(r, noSound)
	}

	place(func(name, file string) error { return os.WriteFile(file, files[name], 0o644) })
	r := convert(true)
	if len(r.images) != 1 || !bytes.Equal(r.images[0], files["textures/brick.png"]) {
		t.Errorf("%d images, want the brick alone", len(r.images))
	}
	if !r.text {
		t.Error("the text is left out")
	}
	if !slices.ContainsFunc(r.staged, func(f sceneimport.StageFile) bool { return bytes.Equal(f.Data, files["sounds/tone.wav"]) }) {
		t.Error("the speaker's sound is left out")
	}
	reported(r, unmarked)
	for _, d := range r.dropped {
		if strings.Contains(d, "//../") || strings.Contains(d, "texture_file brick") {
			t.Errorf("reported %s", d)
		}
	}
	nothing("within the folder", convert(false))

	const secret = "a private file the .blend names"
	place(func(name, file string) error { return os.WriteFile(file, []byte(secret), 0o644) })
	r = convert(true)
	nothing("another kind of file", r)
	reported(r, "texture_format brick: ../textures/brick.png")
	if bytes.Contains(r.glb, []byte(secret)) {
		t.Error("the file's bytes are in the GLB")
	}

	place(func(name, file string) error { return os.Mkdir(file, 0o755) })
	r = convert(true)
	nothing("not a regular file", r)
	reported(r, "texture_file brick: ../textures/brick.png could not be read: open ../textures/brick.png: not a regular file")

	place(func(name, file string) error { return nil })
	r = convert(true)
	nothing("missing", r)
	reported(r, "texture_file brick: ../textures/brick.png was not found (tried ../textures/brick.png, brick.png)")
	for _, d := range r.dropped {
		if strings.Contains(d, root) {
			t.Errorf("the report names a local directory: %s", d)
		}
	}
}

// brickPNG is a 2x2 PNG.
func brickPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := range 4 {
		img.SetNRGBA(i%2, i/2, color.NRGBA{R: uint8(60 * i), G: 90, B: 30, A: 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// silentWAV is a WAV of 100 silent 16-bit samples at 8 kHz.
func silentWAV() []byte {
	b := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, 36+200)...)
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)
	for _, v := range []uint16{1, 1} {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	b = binary.LittleEndian.AppendUint32(b, 8000)
	b = binary.LittleEndian.AppendUint32(b, 16000)
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, 200)
	return append(b, make([]byte, 200)...)
}
