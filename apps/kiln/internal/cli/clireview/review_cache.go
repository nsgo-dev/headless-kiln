package clireview

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// kiln review runs after every change, and most of what it does is the same as in the run before. Each step is kept under the content of all it reads, so that one runs again only when its input is new: the model of each file (BuildCache), the model joined of them, the check of that, each view of it, and, when nothing at all changed, the whole report with its sheet.

// keptPart is a reviewPart as the cache keeps it.
type keptPart struct {
	Names []string   `json:"names"`
	Box   [6]float32 `json:"box"`
}

// keptJoin is what the cache keeps of the joining of several files beside the model it made.
type keptJoin struct {
	Diagnostics []diag.Diagnostic `json:"diagnostics,omitempty"`
	// Parts are the parts of each file.
	Parts [][]keptPart `json:"parts"`
}

// joinSlot is where the model joined of inputs, whose models are built, is kept.
func (b *reviewBuild) joinSlot(inputs []reviewInput) *clicore.BuildCache {
	if b.vars.NoCache {
		return nil
	}
	words := []string{fmt.Sprint(b.ground)}
	for i := range inputs {
		raw, err := os.ReadFile(inputs[i].glb)
		if err != nil {
			return nil
		}
		words = append(words, inputs[i].file, clicore.ContentHash(raw))
	}
	return clicore.OpenContentCache("review join", words...)
}

// joined is the model of inputs joined, from slot when it is there, with the parts of each input filled in.
func (b *reviewBuild) joined(inputs []reviewInput) ([]byte, []diag.Diagnostic, error) {
	slot := b.joinSlot(inputs)
	var kept keptJoin
	if raw, ok := slot.Kept(&kept); ok && len(raw) > 0 && len(kept.Parts) == len(inputs) {
		for i, parts := range kept.Parts {
			for _, p := range parts {
				box := math3d.AABB{Min: math3d.Vec3{X: p.Box[0], Y: p.Box[1], Z: p.Box[2]}, Max: math3d.Vec3{X: p.Box[3], Y: p.Box[4], Z: p.Box[5]}}
				inputs[i].parts = append(inputs[i].parts, reviewPart{names: p.Names, box: box})
			}
		}
		return raw, kept.Diagnostics, nil
	}
	if ds, err := loadInputs(inputs); err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	raw, ds, err := b.join(inputs)
	if err != nil || diag.HasErrors(ds) {
		return raw, ds, err
	}
	kept = keptJoin{Diagnostics: ds, Parts: make([][]keptPart, len(inputs))}
	for i := range inputs {
		for _, p := range inputs[i].parts {
			lo, hi := p.box.Min, p.box.Max
			kept.Parts[i] = append(kept.Parts[i], keptPart{Names: p.names, Box: [6]float32{lo.X, lo.Y, lo.Z, hi.X, hi.Y, hi.Z}})
		}
	}
	slot.Keep(raw, kept)
	return raw, ds, nil
}

// check starts kiln check on the model shown, called name in what it says, and returns what waits for its diagnostics. id is the model's content, or empty for one that is checked every time.
func (b *reviewBuild) check(a *cliassemble2.App, shown, name, id string) func() ([]diag.Diagnostic, error) {
	var slot *clicore.BuildCache
	if id != "" && !b.vars.NoCache {
		slot = clicore.OpenContentCache("review check", id, name)
	}
	var ds []diag.Diagnostic
	if _, ok := slot.Kept(&ds); ok {
		return func() ([]diag.Diagnostic, error) { return ds, nil }
	}
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		if ds, err = runQuiet(a, cliassemble3.CheckCommand, shown); err == nil {
			ds = renamed(ds, shown, name)
			slot.Keep(nil, ds)
		}
	}()
	return func() ([]diag.Diagnostic, error) {
		<-done
		return ds, err
	}
}

// lookFlags are the flags of kiln review that a kept report may come from: what they say is in its key and they name no file that is not. Of a run with another one nothing is kept.
var lookFlags = map[string]bool{
	"o": true, "json": true, "glb": true, "at": true, "texture": true, "as": true, "skip": true, "wear": true, "maps": true, "ground": true, "source": true, "param": true,
	"size": true, "ss": true, "msaa": true, "fxaa": true, "device": true, "shadow-res": true, "fog-shadow-samples": true, "camera": true,
}

// reviewLook is a run of kiln review for the cache.
type reviewLook struct {
	slot *clicore.BuildCache
	// use is how the run used the build cache, which its report says.
	use            climesh.BuildCacheUse
	stdout, stderr bytes.Buffer
}

// keptLook is what the cache keeps of a run beside its sheet.
type keptLook struct {
	Use    climesh.BuildCacheUse `json:"use"`
	Stdout string                `json:"stdout"`
	Stderr string                `json:"stderr,omitempty"`
}

// openLook returns the run of kiln review on files, which writes the sheet out. model is the content of the model it looks at, as modelID gives it, built what building said, and source the finer model it compares with. Nothing of the run is kept when one of them cannot be followed.
func openLook(a *cliassemble2.App, fs *flag.FlagSet, files []string, model, out, source string, built []diag.Diagnostic, use climesh.BuildCacheUse) *reviewLook {
	l := &reviewLook{use: use}
	ok := model != "" && a.OnResult == nil
	words := []string{model, out, source}
	fs.Visit(func(f *flag.Flag) {
		ok = ok && lookFlags[f.Name]
		words = append(words, "-"+f.Name+"="+f.Value.String())
	})
	if source != "" && ok {
		id := modelID(source, clicore.ModelVars{})
		ok = id != ""
		words = append(words, id)
	}
	if !ok {
		return l
	}
	for _, f := range files {
		// The fixes name the source beside a model, in its own unit.
		authored := authoredSource(f)
		words = append(words, f, authored, fmt.Sprint(authoredUnit(authored)))
	}
	said, err := json.Marshal(built)
	if err != nil {
		return l
	}
	l.slot = clicore.OpenContentCache("review", append(words, string(said))...)
	return l
}

// kept returns the sheet of an earlier run that looked at the same, as a PNG, and writes what it reported.
func (l *reviewLook) kept(a *cliassemble2.App) (sheet []byte, report func() error, ok bool) {
	var k keptLook
	sheet, ok = l.slot.Kept(&k)
	if !ok || len(sheet) == 0 {
		return nil, nil, false
	}
	return sheet, func() error {
		// The report says how this run came by its model, not how that one did.
		stdout := strings.Replace(k.Stdout, fmt.Sprintf(`"buildCache": %q`, k.Use), fmt.Sprintf(`"buildCache": %q`, l.use), 1)
		if _, err := io.WriteString(a.Stderr, k.Stderr); err != nil {
			return err
		}
		_, err := io.WriteString(a.Stdout, stdout)
		return err
	}, true
}

// record is a whose output is kept too.
func (l *reviewLook) record(a *cliassemble2.App) *cliassemble2.App {
	if l.slot == nil {
		return a
	}
	sub := *a
	sub.Stdout, sub.Stderr = io.MultiWriter(a.Stdout, &l.stdout), io.MultiWriter(a.Stderr, &l.stderr)
	return &sub
}

// keep stores the run, which ended well, with the sheet it wrote to out.
func (l *reviewLook) keep(out string) {
	if l.slot == nil {
		return
	}
	if sheet, err := os.ReadFile(out); err == nil {
		l.slot.Keep(sheet, keptLook{Use: l.use, Stdout: l.stdout.String(), Stderr: l.stderr.String()})
	}
}

// modelID names the model that path is, or builds with vars, by the content of all its files. It is empty for a scene, which reads more than its references say, and where a file cannot be read.
func modelID(path string, vars clicore.ModelVars) string {
	if vars.NoCache || !clispatial.IsModelFile(path) {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	deps, ok := clicore.BuildDeps(abs)
	if !ok {
		return ""
	}
	words := vars.Args()
	for _, p := range clicore.SortedKeys(deps) {
		words = append(words, p, deps[p])
	}
	return clicore.ContentHash([]byte(strings.Join(words, "\x00")))
}

// seenModel says in kiln review's text when the model is the one of the review before, so that nobody looks for a difference where there is none.
type seenModel struct {
	id    string
	slots []*clicore.BuildCache
}

// openSeen returns the run's seenModel for the model shown, made of files and written to glb, if that is not empty. id is the model's content, or empty when the run keeps nothing.
func openSeen(files []string, glb, shown, id string) *seenModel {
	if id == "" {
		return &seenModel{}
	}
	if strings.EqualFold(filepath.Ext(shown), ".glb") {
		// A file written of a source is the same model under another name.
		if raw, err := os.ReadFile(shown); err == nil {
			id = clicore.ContentHash(raw)
		}
	}
	m := &seenModel{id: id}
	name := func(files ...string) {
		words := make([]string, len(files))
		for i, f := range files {
			abs, err := filepath.Abs(f)
			if err != nil {
				return
			}
			words[i] = abs
		}
		m.slots = append(m.slots, clicore.OpenContentCache("review seen", words...))
	}
	if name(files...); glb != "" {
		name(glb)
	}
	return m
}

// report writes to w that the model is unchanged, if it is, and keeps it for the next run.
func (m *seenModel) report(w io.Writer) {
	same := false
	for _, slot := range m.slots {
		var last string
		_, ok := slot.Kept(&last)
		same = same || ok && last == m.id
		slot.Keep(nil, m.id)
	}
	if same {
		fmt.Fprintln(w, "unchanged: byte for byte the model of the last review, so its views, measures and findings are the same")
	}
}

// reviewView draws views of one model for the sheet, one at a time, and keeps them by its content, id, unless that is empty.
type reviewView struct {
	id   string
	size image.Point
	// session opens the session that draws, when a view is not there yet.
	session func() (*renderanime.Session, error)
	drawing sync.Mutex
}

// slot is where the view of cam is kept, with the options of a session on device.
func (v *reviewView) slot(cam *scene3d.Camera, opts rendercore.Options, device rendercore.DeviceInfo) *clicore.BuildCache {
	if v.id == "" {
		return nil
	}
	opts.W, opts.H = v.size.X, v.size.Y
	return clicore.OpenContentCache("review view", v.id, fmt.Sprintf("%+v", opts), fmt.Sprintf("%+v", device), fmt.Sprintf("%+v", *cam))
}

// kept is the view of cam as an earlier review drew it, or nil.
func (v *reviewView) kept(cam *scene3d.Camera, opts rendercore.Options, device rendercore.DeviceInfo) *image.RGBA {
	if raw, ok := v.slot(cam, opts, device).Kept(&struct{}{}); ok {
		if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
			if img, ok := img.(*image.RGBA); ok {
				return img
			}
		}
	}
	return nil
}

// frame draws the view of cam and keeps it.
func (v *reviewView) frame(cam *scene3d.Camera, opts rendercore.Options, device rendercore.DeviceInfo) (*image.RGBA, error) {
	v.drawing.Lock()
	defer v.drawing.Unlock()
	s, err := v.session()
	if err != nil {
		return nil, err
	}
	img, _, err := s.Frame(cam)
	// Only what a PNG gives back as it was is kept.
	if slot := v.slot(cam, opts, device); err == nil && slot != nil && img.Opaque() {
		var raw bytes.Buffer
		if png.Encode(&raw, img) == nil {
			slot.Keep(raw.Bytes(), struct{}{})
		}
	}
	return img, err
}
