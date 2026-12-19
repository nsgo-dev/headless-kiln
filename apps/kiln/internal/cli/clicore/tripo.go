package clicore

import (
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
)

// tripoGenFlags are the flags every generation operation takes; tripoFlags add each operation's own.
var tripoGenFlags = []string{"o", "model", "seed", "texture-seed", "face-limit", "texture", "pbr", "texture-quality", "geometry-quality", "quad", "smart-low-poly", "auto-size", "region", "base-url", "poll", "timeout", "dry-run", "force"}

var TripoFlags = map[string][]string{
	"text":      append(slices.Clone(tripoGenFlags), "negative", "image-seed"),
	"image":     append(slices.Clone(tripoGenFlags), "autofix"),
	"multiview": tripoGenFlags,
	"task":      {"o", "wait", "region", "base-url", "poll", "timeout"},
	"balance":   {"region", "base-url"},
	"login":     {"region", "key", "no-wait"},
	"logout":    {},
}

type TripoOpts struct {
	Out, Model, Negative, TextureQuality, GeometryQuality, Region, BaseURL string        `json:"-" yaml:"-" xml:"-"`
	Seed, TextureSeed, ImageSeed, FaceLimit                                int           `json:"-" yaml:"-" xml:"-"`
	Texture, Pbr, Quad, SmartLowPoly, AutoSize, Autofix                    bool          `json:"-" yaml:"-" xml:"-"`
	Wait, Key, NoWait, DryRun, Force, AsJSON                               bool          `json:"-" yaml:"-" xml:"-"`
	Poll, Timeout                                                          time.Duration `json:"-" yaml:"-" xml:"-"`
	Set                                                                    map[string]bool
}

// tripoResult is the -json document of kiln tripo.
type TripoResult struct {
	JSONResult
	Operation string              `json:"operation"`
	Region    string              `json:"region,omitempty"`
	Model     string              `json:"model,omitempty"`
	TaskID    string              `json:"taskId,omitempty"`
	Task      *gen.TripoTask      `json:"task,omitempty"`
	Output    *gen.Output         `json:"output,omitempty"`
	Mesh      *TripoMesh          `json:"mesh,omitempty"`
	Balance   *gen.TripoBalance   `json:"balance,omitempty"`
	Login     *TripoLogin         `json:"login,omitempty"`
	DryRun    bool                `json:"dryRun,omitempty"`
	Request   *gen.RequestPreview `json:"request,omitempty"`
	NeedsKey  *GenNeedsKey        `json:"needsKey,omitempty"`
}

// tripoMesh is what kiln measured on the model it loaded back.
type TripoMesh struct {
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
	Meshes    int `json:"meshes"`
	Materials int `json:"materials"`
}

// tripoLogin reports a sign-in. The device code and the key never appear in it.
type TripoLogin struct {
	// Status is approved, pending, denied, expired or unavailable, or stored for a pasted key.
	Status          string `json:"status"`
	VerificationURL string `json:"verificationUrl,omitempty"`
	UserCode        string `json:"userCode,omitempty"`
	Expires         string `json:"expires,omitempty"`
	Stored          string `json:"stored,omitempty"`
	Masked          string `json:"masked,omitempty"`
	KeyPage         string `json:"keyPage"`
}

// tripoSpecOf builds the request of a text, image or multiview run from its arguments and flags.
func TripoSpecOf(op string, args []string, o *TripoOpts) (*gen.TripoSpec, error) {
	s := &gen.TripoSpec{Operation: map[string]string{"text": gen.TripoText, "image": gen.TripoImage, "multiview": gen.TripoMultiview}[op], Model: o.Model,
		FaceLimit: o.FaceLimit, TextureQuality: o.TextureQuality, GeometryQuality: o.GeometryQuality, Quad: o.Quad, SmartLowPoly: o.SmartLowPoly, AutoSize: o.AutoSize, Autofix: o.Autofix}
	if o.Set["texture"] {
		s.Texture = &o.Texture
	}
	if o.Set["pbr"] {
		s.PBR = &o.Pbr
	} else if o.Set["texture"] && !o.Texture {
		// pbr defaults to true and would turn the texture back on.
		s.PBR = new(bool)
	}
	for name, dst := range map[string]**int{"seed": &s.ModelSeed, "texture-seed": &s.TextureSeed, "image-seed": &s.ImageSeed} {
		if o.Set[name] {
			v := map[string]int{"seed": o.Seed, "texture-seed": o.TextureSeed, "image-seed": o.ImageSeed}[name]
			*dst = &v
		}
	}
	switch op {
	case "text":
		s.Prompt, s.Negative = strings.TrimSpace(strings.Join(args, " ")), o.Negative
		if s.Prompt == "" {
			return nil, Usagef("tripo text takes a prompt")
		}
	case "image":
		if len(args) != 1 {
			return nil, Usagef("tripo image takes one image file or URL")
		}
		in, err := tripoInput("image", args[0])
		if err != nil {
			return nil, err
		}
		s.Inputs = []gen.TripoInput{in}
	case "multiview":
		if len(args) < 2 || len(args) > len(gen.TripoViews) {
			return nil, Usagef("tripo multiview takes the front, left, back and right views in that order, - for one it leaves out: at least the front and one other")
		}
		for i, arg := range args {
			if arg == "-" || arg == "" {
				continue
			}
			in, err := tripoInput(gen.TripoViews[i], arg)
			if err != nil {
				return nil, err
			}
			s.Inputs = append(s.Inputs, in)
		}
	}
	if err := s.Validate(); err != nil {
		return nil, Usagef("%v", err)
	}
	return s, nil
}

// tripoInput is a URL as given, or a local image read for upload.
func tripoInput(role, arg string) (gen.TripoInput, error) {
	if strings.HasPrefix(arg, "https://") || strings.HasPrefix(arg, "http://") {
		return gen.TripoInput{Role: role, URL: arg}, nil
	}
	in, err := gen.ReadInput(arg, role)
	if err != nil {
		return gen.TripoInput{}, Usagef("%s: %v", role, err)
	}
	return gen.TripoInput{Role: role, File: in}, nil
}

func OrRegion(r string) string {
	if r == "" {
		return gen.TripoOverseas
	}
	return r
}
