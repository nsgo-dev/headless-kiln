// Package gltfvalidate checks glTF 2.0 assets, .gltf and .glb, against the specification and the ratified extensions Kiln writes, and reports what it finds in the shape of the Khronos glTF-Validator's report, with the same issue codes and severities where the Khronos validator has an equivalent check.
//
// It reads the JSON and the binary chunk itself rather than through a loader, so it reports what the file holds, not what a loader made of it: the GLB container, the schema of every object and extension, references, buffer and accessor layout, the formats each attribute semantic allows, and the accessor data (bounds, indices, unit vectors, skin weights and joints, animation keys, inverse bind matrices) and embedded image signatures. It imports only the standard library.
package gltfvalidate

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Version is the validatorVersion reports carry.
const Version = "kiln-gltfvalidate/1"

// Options tune a validation.
type Options struct {
	// ReadURI returns the bytes of an external resource the asset references by a relative URI, already unescaped. When nil, external buffers and images are not read, and the checks of the data they hold are skipped.
	ReadURI func(uri string) ([]byte, error)
	// GLB reads the input as a GLB container even when it does not start with the GLB magic, as a file named .glb is.
	GLB bool
	// MaxIssues stops recording messages after this many, setting Truncated; zero records them all.
	MaxIssues int
}

// ref is a reference recorded while checking the schema and resolved once every collection is read.
type ref struct {
	ptr   string
	index int
}

type checker struct {
	opts      Options
	msgs      []Message
	truncated bool
	reported  map[string]bool

	isGLB  bool
	bin    []byte
	hasBin bool

	doc     *document
	extUsed map[string]bool
	extSeen map[string]bool

	meshoptRefs     []ref
	dracoRefs       []ref
	materialLODRefs []ref

	// noData marks accessors whose elements an extension provides, such as Draco, so their data is not checked.
	noData map[int]bool
	// decoded caches accessor data by index; a nil entry means the data is unavailable.
	decoded map[int][]float64
	// images holds what was learned of each image's data, by index.
	images map[int]*imageData
	// animated marks nodes an animation channel targets.
	animated map[int]bool
	// meshSkins lists, by mesh index, the skins the nodes instancing the mesh use.
	meshSkins map[int][]int
	// animInputs and quatOutputs mark the accessors of animation keys and of rotation keyframes, by accessor index; quatOutputs holds the interpolation.
	animInputs  map[int]bool
	quatOutputs map[int]string
	// ibmJoints holds the joint count of the skins whose inverse bind matrices each accessor holds.
	ibmJoints map[int]int
}

func newChecker(opts Options) *checker {
	return &checker{
		opts:        opts,
		reported:    map[string]bool{},
		doc:         &document{scene: -1},
		extUsed:     map[string]bool{},
		extSeen:     map[string]bool{},
		noData:      map[int]bool{},
		decoded:     map[int][]float64{},
		images:      map[int]*imageData{},
		animated:    map[int]bool{},
		meshSkins:   map[int][]int{},
		animInputs:  map[int]bool{},
		quatOutputs: map[int]string{},
		ibmJoints:   map[int]int{},
	}
}

// glbMagic is "glTF" read as a little-endian uint32.
const glbMagic = 0x46546C67

// Validate checks one asset: data is the .gltf JSON or the .glb container, and uri names it in the report.
func Validate(data []byte, uri string, opts Options) Report {
	c := newChecker(opts)
	rep := Report{URI: uri, ValidatorVersion: Version, MimeType: "model/gltf+json"}
	jsonData := data
	if opts.GLB || bytes.HasPrefix(data, []byte("glTF")) {
		c.isGLB = true
		rep.MimeType = "model/gltf-binary"
		jsonData = c.readGLB(data)
	}
	if jsonData != nil {
		v, err := parseJSON(jsonData)
		if err != nil {
			c.add("INVALID_JSON", "", err.Error())
		} else {
			c.parseRoot(v)
			c.loadBuffers()
			c.link()
			c.checkImages()
			c.checkData()
			c.checkUnused()
			rep.Info = c.info()
		}
	}
	rep.Issues = c.issues()
	return rep
}

// ValidateFile reads and checks the asset at path, reading the external resources it references relative to its directory unless opts.ReadURI is set.
func ValidateFile(path string, opts Options) Report {
	data, err := os.ReadFile(path)
	if err != nil {
		c := newChecker(opts)
		c.add("IO_ERROR", "", err.Error())
		return Report{URI: path, ValidatorVersion: Version, MimeType: mimeOfName(path), Issues: c.issues()}
	}
	if opts.ReadURI == nil {
		dir := filepath.Dir(path)
		opts.ReadURI = func(uri string) ([]byte, error) {
			return os.ReadFile(filepath.Join(dir, filepath.FromSlash(uri)))
		}
	}
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		opts.GLB = true
	}
	return Validate(data, path, opts)
}

func mimeOfName(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		return "model/gltf-binary"
	}
	return "model/gltf+json"
}

func (c *checker) issues() Issues {
	is := Issues{Messages: c.msgs, Truncated: c.truncated}
	if is.Messages == nil {
		is.Messages = []Message{}
	}
	is.recount()
	return is
}

func (is *Issues) recount() {
	is.NumErrors, is.NumWarnings, is.NumInfos, is.NumHints = 0, 0, 0, 0
	for _, m := range is.Messages {
		switch m.Severity {
		case SeverityError:
			is.NumErrors++
		case SeverityWarning:
			is.NumWarnings++
		case SeverityInfo:
			is.NumInfos++
		default:
			is.NumHints++
		}
	}
}

// Filter returns the report without the messages less severe than maxSeverity and those whose code is in ignore, with the counts recomputed.
func (r Report) Filter(maxSeverity Severity, ignore []string) Report {
	kept := make([]Message, 0, len(r.Issues.Messages))
	for _, m := range r.Issues.Messages {
		if m.Severity <= maxSeverity && !slices.Contains(ignore, m.Code) {
			kept = append(kept, m)
		}
	}
	r.Issues.Messages = kept
	r.Issues.recount()
	return r
}
