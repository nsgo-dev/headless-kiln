package sceneexport3mf

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image/color"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/hpinc/go3mf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// threeMFUnits are the 3MF unit attributes of the units SolidOptions accepts.
var threeMFUnits = map[string]go3mf.Units{
	"mm": go3mf.UnitMillimeter,
	"cm": go3mf.UnitCentimeter,
	"in": go3mf.UnitInch,
}

// Encode3MF serializes every visible drawable in b to a 3MF Core package: one mesh object per scene object, named after it, Z-up as the 3MF build volume is, with a build item each and the base colours of its parts as base materials; skinned parts are written at their rest pose. It returns the package bytes, the triangle count and the objects that are not closed manifold solids, which 3MF expects every model object to be; the file is still written, and a slicer may repair them.
func Encode3MF(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, int, []sceneexportsolid.SolidIssue, error) {
	unit := opts.Unit
	if unit == "" || unit == "m" {
		unit = "mm"
	}
	u, ok := threeMFUnits[unit]
	if !ok {
		return nil, 0, nil, fmt.Errorf("scene: unknown export unit %q (want m, mm, cm or in)", opts.Unit)
	}
	scale, _ := scenecore1.UnitScale(unit)
	s, err := sceneexportsolid.CollectSolids(b, opts.MaterialNames)
	if err != nil {
		return nil, 0, nil, err
	}
	// A 3MF mesh object needs at least four triangles, the fewest that close a solid, so smaller objects (a ground quad, a card) are left out and reported instead of failing the whole package.
	issues := s.Issues()
	kept := s.Objects[:0:0]
	for _, o := range s.Objects {
		if len(o.Tris) >= min3MFTriangles {
			kept = append(kept, o)
			continue
		}
		for i := range issues {
			if issues[i].Object == o.Name {
				issues[i].Omitted = true
			}
		}
	}
	s.Objects = kept

	m := &go3mf.Model{Units: u, Language: "en-US"}
	const matsID = 1
	bm := &go3mf.BaseMaterials{ID: matsID}
	for _, mat := range s.Materials {
		bm.Materials = append(bm.Materials, go3mf.Base{
			Name:  mat.Name,
			Color: color.RGBA{R: mat.Rgba[0], G: mat.Rgba[1], B: mat.Rgba[2], A: mat.Rgba[3]},
		})
	}
	m.Resources.Assets = append(m.Resources.Assets, bm)
	for oi, o := range s.Objects {
		id := uint32(matsID + 1 + oi)
		// The object takes its most used material, so only the triangles of the others carry one.
		counts := make([]int, len(s.Materials))
		for _, mi := range o.Mat {
			counts[mi]++
		}
		main := 0
		for i, n := range counts {
			if n > counts[main] {
				main = i
			}
		}
		mesh := &go3mf.Mesh{}
		mesh.Vertices.Vertex = make([]go3mf.Point3D, len(o.Pos))
		for i, p := range o.Pos {
			c := scenecore1.ZUp(p, scale)
			mesh.Vertices.Vertex[i] = go3mf.Point3D{float32(c[0]), float32(c[1]), float32(c[2])}
		}
		mesh.Triangles.Triangle = make([]go3mf.Triangle, len(o.Tris))
		for i, t := range o.Tris {
			mi := uint32(o.Mat[i])
			mesh.Triangles.Triangle[i] = go3mf.Triangle{V1: uint32(t[0]), V2: uint32(t[1]), V3: uint32(t[2]), PID: matsID, P1: mi, P2: mi, P3: mi}
		}
		m.Resources.Objects = append(m.Resources.Objects, &go3mf.Object{
			ID: id, Name: o.Name, Type: go3mf.ObjectTypeModel, PID: matsID, PIndex: uint32(main), Mesh: mesh,
		})
		m.Build.Items = append(m.Build.Items, &go3mf.Item{ObjectID: id})
	}
	if err := m.Validate(); err != nil {
		return nil, 0, nil, fmt.Errorf("scene: 3mf: %w", err)
	}
	var buf bytes.Buffer
	enc := go3mf.NewEncoder(&buf)
	// Four decimals of a millimetre are the library default; six keep inch and centimetre files at the same resolution.
	enc.FloatPrecision = 6
	if err := enc.Encode(m); err != nil {
		return nil, 0, nil, fmt.Errorf("scene: 3mf: %w", err)
	}
	out, err := deterministicZip(buf.Bytes())
	if err != nil {
		return nil, 0, nil, fmt.Errorf("scene: 3mf: %w", err)
	}
	return out, s.Triangles(), issues, nil
}

// min3MFTriangles is the fewest triangles the 3MF Core specification allows in a mesh object.
const min3MFTriangles = 4

// zipEpoch is the modification time every 3MF entry gets, the earliest a zip can store.
var zipEpoch = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// deterministicZip rewrites the OPC package go3mf writes so the same model gives the same bytes: its entries are stamped with the clock and its content types listed in map order, so the entries get zipEpoch and the content types are sorted.
func deterministicZip(pkg []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		if f.Name == "[Content_Types].xml" {
			data = sortContentTypes(data)
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: zipEpoch})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// sortContentTypes sorts the Default and Override lines of an indented [Content_Types].xml, Defaults first.
func sortContentTypes(data []byte) []byte {
	lines := strings.Split(string(data), "\n")
	var head, items, tail []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "<Default ") || strings.HasPrefix(t, "<Override "):
			items = append(items, l)
		case len(items) == 0:
			head = append(head, l)
		default:
			tail = append(tail, l)
		}
	}
	slices.Sort(items)
	return []byte(strings.Join(slices.Concat(head, items, tail), "\n"))
}
