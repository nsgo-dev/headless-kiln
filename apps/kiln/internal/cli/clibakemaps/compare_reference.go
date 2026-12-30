package clibakemaps

import (
	"fmt"
	"image"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// ReferenceSource is where the views CompareReference compares with come from and what is held against them, for its findings.
type ReferenceSource struct {
	// File and Data are the *.reference.yaml file; with Direct each view is the image of its own -ref-* flag instead.
	File   string
	Data   []byte
	Direct bool
	// Subject names what is compared, "the model" or a quoted -target, and WholeScene is whether that is a whole scene, whose ground or backdrop may be what reaches the view's edge.
	Subject    string
	WholeScene bool
}

// ReferenceComparison is one view of a reference held against the model.
type ReferenceComparison struct {
	Reference ReferenceView
	// Cam shows the reference's rectangle, and Mask is the model's silhouette through it.
	Cam   *scene3d.Camera
	Mask  mediacore.Mask
	Masks *mediacore.MaskComparison
	View  CompareView
}

// LoadReference reads the *.reference.yaml file at path and the images it names. The views are nil when the file does not parse; an image that cannot be used is an error diagnostic and leaves the others.
func LoadReference(path string) (ReferenceSource, []ReferenceView, []diag.Diagnostic, error) {
	src := ReferenceSource{File: path, Subject: "the model"}
	var err error
	if src.Data, err = os.ReadFile(path); err != nil {
		return src, nil, nil, err
	}
	doc, ds := sceneparams.ParseReference(path, src.Data)
	if doc == nil {
		return src, nil, ds, nil
	}
	views, vds := LoadReferenceViews(path, src.Data, doc)
	return src, views, append(ds, vds...), nil
}

// CompareReference compares m's silhouette with every view, as kiln compare reports it, and warns of a reference whose background was not separated and of a model a view cuts off or misses.
func CompareReference(m CompareModel, views []ReferenceView, src ReferenceSource) ([]ReferenceComparison, []diag.Diagnostic, error) {
	var ds []diag.Diagnostic
	out := make([]ReferenceComparison, 0, len(views))
	for _, rv := range views {
		w, h := rv.Rect.Dx(), rv.Rect.Dy()
		cam, err := rv.FullCamera(m.Bounds())
		if err != nil {
			return nil, ds, err
		}
		mask, err := m.Silhouette(cam, w, h)
		if err != nil {
			return nil, ds, err
		}
		file, field := src.File, fmt.Sprintf("views[%d]", rv.Index)
		imgField := field + ".image"
		if src.Direct {
			file, field = rv.Spec.Image, "ref-"+rv.Spec.View
			imgField = field
		}
		warn := func(code, field, msg, fix string) {
			var line, col int
			if !src.Direct {
				line, col = loaderr.FindField(src.Data, field)
			}
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageCompare, File: file, Line: line, Column: col, Field: field, Message: msg, Fix: fix})
		}
		if share := float64(rv.Mask.Count()) / float64(w*h); share < CompareMaskMin || share > CompareMaskMax {
			warn(diag.CodeReferenceMask, imgField,
				fmt.Sprintf("the %s reference's silhouette covers %.1f%% of its rectangle, so the background was probably not separated from the subject", rv.Spec.View, share*100),
				"give the image an alpha channel, set background to the colour around the subject, or close the subject's outline so the background fill cannot leak inside")
		}
		if empty := mask.Count() == 0; empty || mask.TouchesBorder() {
			msg := fmt.Sprintf("%s reaches the edge of the %s view, so its area and extent are cut off there", src.Subject, rv.Spec.View)
			fix := "widen rect or lower metresPerPixel so the whole model fits, or check the anchor"
			if rv.Spec.Camera != nil {
				fix = "check the camera: solve it again with kiln reference -perspective, from lines along the model's own axes and a scale in metres"
			}
			if empty {
				msg = fmt.Sprintf("none of %s falls inside the %s view, so nothing was compared", src.Subject, rv.Spec.View)
				fix = "check that anchor.pixel is inside the rectangle (it counts from rect's top-left corner), that anchor.point lies on the model, and that metresPerPixel is metres, not millimetres or centimetres"
				if rv.Spec.Camera != nil {
					fix = "check that the camera faces the model: its solve origin must be a point of the model, its scale in metres, and its lines along the model's own axes"
				}
			}
			if src.WholeScene {
				fix += "; pass -target with the subject's id when the scene has a ground or backdrop"
			}
			warn(diag.CodeReferenceClipped, field, msg, fix)
		}
		c, v := CompareView1(m, rv, cam, mask)
		out = append(out, ReferenceComparison{Reference: rv, Cam: cam, Mask: mask, Masks: c, View: v})
	}
	return out, ds, nil
}

// ReferenceColor returns the colour image of rv, a view of the reference file at path with contents data, or nil when it has none. One that cannot be read or is not the size of the view's rectangle is a diagnostic.
func ReferenceColor(path string, data []byte, rv ReferenceView) (image.Image, []diag.Diagnostic) {
	if rv.Spec.Color == "" {
		return nil, nil
	}
	file, field := filepath.FromSlash(rv.Spec.Color), fmt.Sprintf("views[%d].color", rv.Index)
	if !filepath.IsAbs(file) {
		file = filepath.Join(filepath.Dir(path), file)
	}
	img, err := ReadImage(file)
	if err != nil {
		return nil, []diag.Diagnostic{scenecore3.ReferenceDiagnostic(path, data, field, "point color at a PNG or JPEG file, relative to the reference file", "cannot read the %s colour image: %v", rv.Spec.View, err)}
	}
	if b, w, h := img.Bounds(), rv.Rect.Dx(), rv.Rect.Dy(); b.Dx() != w || b.Dy() != h {
		return nil, []diag.Diagnostic{scenecore3.ReferenceDiagnostic(path, data, field, fmt.Sprintf("give a %dx%d colour image, the size of the view's rectangle", w, h), "the %s colour image is %dx%d, but the view's rectangle is %dx%d", rv.Spec.View, b.Dx(), b.Dy(), w, h)}
	}
	return img, nil
}
