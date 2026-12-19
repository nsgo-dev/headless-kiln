package osm

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// lakeXML is a synthetic lake drawn as a multipolygon of three ways, the second against the ring's direction, with an island, and a tagged building way.
const lakeXML = `<?xml version="1.0" encoding="UTF-8"?>
<osm version="0.6" generator="kiln test">
  <bounds minlat="45.0000" minlon="7.0000" maxlat="45.0020" maxlon="7.0020"/>
  <node id="1" lat="45.0000" lon="7.0000"/>
  <node id="2" lat="45.0000" lon="7.0010"/>
  <node id="3" lat="45.0010" lon="7.0010"/>
  <node id="4" lat="45.0010" lon="7.0000"/>
  <node id="5" lat="45.0004" lon="7.0004"/>
  <node id="6" lat="45.0004" lon="7.0006"/>
  <node id="7" lat="45.0006" lon="7.0005"/>
  <node id="8" lat="45.0015" lon="7.0015"><tag k="amenity" v="bench"/></node>
  <node id="9" lat="45.0099" lon="7.0099" action="delete"/>
  <way id="10"><nd ref="1"/><nd ref="2"/></way>
  <way id="11"><nd ref="4"/><nd ref="3"/><nd ref="2"/></way>
  <way id="12"><nd ref="4"/><nd ref="1"/></way>
  <way id="13"><nd ref="5"/><nd ref="6"/><nd ref="7"/><nd ref="5"/></way>
  <way id="14"><nd ref="1"/><nd ref="2"/><nd ref="3"/><nd ref="1"/><tag k="building" v="yes"/><tag k="height" v="12 m"/></way>
  <relation id="20">
    <member type="way" ref="10" role="outer"/>
    <member type="way" ref="11" role="outer"/>
    <member type="way" ref="12" role="outer"/>
    <member type="way" ref="13" role="inner"/>
    <member type="node" ref="8" role=""/>
    <tag k="type" v="multipolygon"/>
    <tag k="natural" v="water"/>
  </relation>
  <changeset id="99"/>
</osm>
`

const lakeJSON = `{
  "version": 0.6,
  "elements": [
    {"type": "node", "id": 1, "lat": 45.0000, "lon": 7.0000},
    {"type": "node", "id": 2, "lat": 45.0000, "lon": 7.0010},
    {"type": "node", "id": 3, "lat": 45.0010, "lon": 7.0010},
    {"type": "node", "id": 4, "lat": 45.0010, "lon": 7.0000},
    {"type": "node", "id": 5, "lat": 45.0004, "lon": 7.0004},
    {"type": "node", "id": 6, "lat": 45.0004, "lon": 7.0006},
    {"type": "node", "id": 7, "lat": 45.0006, "lon": 7.0005},
    {"type": "node", "id": 8, "lat": 45.0015, "lon": 7.0015, "tags": {"amenity": "bench"}},
    {"type": "way", "id": 10, "nodes": [1, 2]},
    {"type": "way", "id": 11, "nodes": [4, 3, 2]},
    {"type": "way", "id": 12, "nodes": [4, 1]},
    {"type": "way", "id": 13, "nodes": [5, 6, 7, 5]},
    {"type": "way", "id": 14, "nodes": [1, 2, 3, 1], "tags": {"building": "yes", "height": "12 m"}},
    {"type": "relation", "id": 20, "members": [
      {"type": "way", "ref": 10, "role": "outer"},
      {"type": "way", "ref": 11, "role": "outer"},
      {"type": "way", "ref": 12, "role": "outer"},
      {"type": "way", "ref": 13, "role": "inner"},
      {"type": "node", "ref": 8, "role": ""}
    ], "tags": {"type": "multipolygon", "natural": "water"}},
    {"type": "count", "id": 0, "tags": {"nodes": "8"}}
  ]
}`

func TestDecodeXMLAndJSONAgree(t *testing.T) {
	for _, tc := range []struct {
		name, src, format string
		centre            float64
	}{{"xml", lakeXML, FormatXML, 45.001}, {"json", lakeJSON, FormatOverpass, 45.00075}} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := Decode([]byte("\ufeff\n" + tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if d.Format != tc.format || len(d.Nodes) != 8 || len(d.Ways) != 5 || len(d.Relations) != 1 {
				t.Fatalf("decoded %s: %d nodes, %d ways, %d relations", d.Format, len(d.Nodes), len(d.Ways), len(d.Relations))
			}
			if d.Nodes[8].Tags["amenity"] != "bench" || d.Nodes[1].Tags != nil {
				t.Fatalf("node tags %v %v", d.Nodes[8].Tags, d.Nodes[1].Tags)
			}
			b := d.Way(14)
			if b == nil || !b.Closed() || b.Tags["height"] != "12 m" || d.Way(10).Closed() {
				t.Fatalf("way 14 %+v", b)
			}
			rel := d.Relation(20)
			if rel == nil || !IsArea(rel) || len(rel.Members) != 5 || rel.Members[3] != (Member{Type: "way", Ref: 13, Role: "inner"}) {
				t.Fatalf("relation %+v", rel)
			}
			polys, err := d.Multipolygon(rel)
			if err != nil {
				t.Fatal(err)
			}
			if len(polys) != 1 || len(polys[0].Inners) != 1 {
				t.Fatalf("polygons %+v", polys)
			}
			// Way 10 starts the ring, way 11 joins reversed and way 12 closes it.
			if want := []int64{1, 2, 3, 4, 1}; !slices.Equal(polys[0].Outer, want) {
				t.Fatalf("outer %v, want %v", polys[0].Outer, want)
			}
			if want := []int64{5, 6, 7, 5}; !slices.Equal(polys[0].Inners[0], want) {
				t.Fatalf("inner %v", polys[0].Inners[0])
			}
			// The XML file's bounds give its centre; the JSON file has none, so its nodes do.
			lat, lon, ok := d.Centre()
			if !ok || math.Abs(lat-tc.centre) > 1e-12 || math.Abs(lon-(tc.centre-38)) > 1e-12 {
				t.Fatalf("centre %v %v, want %v", lat, lon, tc.centre)
			}
		})
	}
}

func TestDecodeOverpassGeometry(t *testing.T) {
	src := `{"elements": [
	  {"type": "node", "id": 2, "lat": 1, "lon": 2, "tags": {"name": "kept"}},
	  {"type": "way", "id": 5, "nodes": [1, 2], "geometry": [{"lat": 1, "lon": 1}, {"lat": 9, "lon": 9}], "tags": {"railway": "rail"}}
	]}`
	d, err := Decode([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.Nodes[1]; n == nil || n.Lat != 1 || n.Lon != 1 {
		t.Fatalf("geometry node %+v", n)
	}
	if n := d.Nodes[2]; n.Lat != 1 || n.Tags["name"] != "kept" {
		t.Fatalf("listed node %+v", n)
	}
}

func TestAssembleRingsErrors(t *testing.T) {
	if _, err := AssembleRings([][]int64{{1, 2}, {2, 3}}); err == nil || !strings.Contains(err.Error(), "stops open at node 3") {
		t.Fatalf("open ring: %v", err)
	}
	if _, err := AssembleRings([][]int64{{1, 2, 1}}); err == nil {
		t.Fatal("two-node ring")
	}
	rings, err := AssembleRings([][]int64{{3, 4}, {1, 2, 3}, {4, 1}, {7, 8, 9, 7}})
	if err != nil || len(rings) != 2 || !slices.Equal(rings[0], []int64{3, 4, 1, 2, 3}) {
		t.Fatalf("rings %v %v", rings, err)
	}
}

func TestMultipolygonErrors(t *testing.T) {
	d, err := Decode([]byte(lakeXML))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		members []Member
		want    string
	}{
		{[]Member{{Type: "way", Ref: 404, Role: "outer"}}, "not in the file"},
		{[]Member{{Type: "way", Ref: 10, Role: "outer"}, {Type: "way", Ref: 11, Role: "outer"}}, "stops open"},
		{[]Member{{Type: "way", Ref: 13, Role: "inner"}}, "no outer ring"},
		{[]Member{{Type: "way", Ref: 13, Role: "outer"}, {Type: "way", Ref: 14, Role: "inner"}}, "lies in no outer ring"},
		{[]Member{{Type: "way", Ref: 13, Role: "label"}}, "not outer or inner"},
	} {
		if _, err := d.Multipolygon(&Relation{ID: 1, Members: tc.members, Tags: map[string]string{"type": "multipolygon"}}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v, want %q", tc.members, err, tc.want)
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"", "empty"},
		{"PBF\x00", "pbf"},
		{"<html/>", "root element"},
		{`<osm><node id="x" lat="1" lon="1"/></osm>`, "not an integer"},
		{`<osm><node id="1" lat="91" lon="1"/></osm>`, "outside"},
		{`<osm><node id="1" lat="a" lon="1"/></osm>`, "not a number"},
		{`<osm><node id="1" lat="1" lon="1"/><node id="1" lat="1" lon="1"/></osm>`, "twice"},
		{`<osm><way id="1"><nd ref="1"/><tag k="a" v="1"/><tag k="a" v="2"/></way></osm>`, "tag \"a\" appears twice"},
		{`<osm><relation id="1"><member type="area" ref="1" role=""/></relation></osm>`, "not node, way or relation"},
		{`<osm><bounds minlat="2" minlon="0" maxlat="1" maxlon="1"/></osm>`, "bounds"},
		{`<osm><node id="1" lat="1" lon="1">`, "xml"},
		{`{"version": 0.6}`, "no elements"},
		{`{"elements": [{"type": "node", "lat": 1, "lon": 1}]}`, "no id"},
		{`{"elements": [{"type": "node", "id": 1}]}`, "no lat and lon"},
		{`{"elements": [{"type": "way", "id": 1, "nodes": [1, 2], "geometry": [{"lat": 1, "lon": 1}]}]}`, "geometry points"},
		{`{"elements": [{"type": "way", "id": 1.5}]}`, "json"},
		{`{"elements": [{"type": "node", "id": 1, "lat": 1, "lon": 1, "tags": {"a": 1}}]}`, "json"},
	} {
		if _, err := Decode([]byte(tc.src)); err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
			t.Errorf("Decode(%q) = %v, want an error containing %q", tc.src, err, tc.want)
		}
	}
}

// TestProjectionKnownOffsets holds the projection to distances along the meridian and the parallel that WGS 84 gives in closed form: a meridian arc of dφ is M dφ and a parallel arc of dλ is N cos φ dλ, with the radii of curvature M and N, which a tangent plane matches to within millimetres a kilometre out.
func TestProjectionKnownOffsets(t *testing.T) {
	for _, lat0 := range []float64{0, 35.6812, 51.5, -33.86, 64.1} {
		p, err := NewProjection(lat0, 139.7671)
		if err != nil {
			t.Fatal(err)
		}
		s := math.Sin(lat0 * math.Pi / 180)
		w := math.Sqrt(1 - wgs84E2*s*s)
		m := wgs84A * (1 - wgs84E2) / (w * w * w)
		n := wgs84A / w
		const d = 0.009 // degrees, about a kilometre
		x, z := p.Project(lat0, 139.7671+d)
		if want := n * math.Cos(lat0*math.Pi/180) * d * math.Pi / 180; math.Abs(x-want) > 0.003 || math.Abs(z) > 0.1 {
			t.Errorf("lat %v: east offset = %v, %v; want %v, 0", lat0, x, z, want)
		}
		x, z = p.Project(lat0+d, 139.7671)
		if want := m * d * math.Pi / 180; math.Abs(-z-want) > 0.003 || math.Abs(x) > 1e-6 {
			t.Errorf("lat %v: north offset = %v, %v; want 0, %v", lat0, x, -z, want)
		}
		if x, z := p.Project(lat0, 139.7671); x != 0 || z != 0 {
			t.Errorf("origin projects to %v, %v", x, z)
		}
		// A kilometre out the ground lies about 8 cm below the plane.
		if drop := p.Drop(lat0+d, 139.7671); drop < 0.07 || drop > 0.09 {
			t.Errorf("lat %v: drop %v", lat0, drop)
		}
		for _, pt := range [][2]float64{{120, -340}, {-2500, 1800}, {0, 0}} {
			lat, lon := p.Unproject(pt[0], pt[1])
			x, z := p.Project(lat, lon)
			if math.Hypot(x-pt[0], z-pt[1]) > 1e-6 {
				t.Errorf("lat %v: unproject %v -> %v,%v -> %v,%v", lat0, pt, lat, lon, x, z)
			}
		}
	}
	if _, err := NewProjection(91, 0); err == nil {
		t.Fatal("latitude 91")
	}
}

func TestParseValues(t *testing.T) {
	for s, want := range map[string]float64{"12": 12, "12.5 m": 12.5, "3m": 3, "40'": 12.192, `12'6"`: 3.81, "1 km": 1000, "10 ft": 3.048} {
		if got, ok := ParseLength(s); !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("ParseLength(%q) = %v %v, want %v", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "tall", "-3", "2;3", "NaN", "3 mm"} {
		if v, ok := ParseLength(s); ok {
			t.Errorf("ParseLength(%q) = %v", s, v)
		}
	}
	if n, ok := ParseCount("2.5"); !ok || n != 3 {
		t.Errorf("ParseCount(2.5) = %v %v", n, ok)
	}
	if _, ok := ParseCount("2;3"); ok {
		t.Error("ParseCount(2;3)")
	}
	if !Yes("viaduct") || Yes("no") || Yes("") {
		t.Error("Yes")
	}
}

// FuzzDecode checks that no input panics the readers or the ring assembly, and that what decodes is self-consistent.
func FuzzDecode(f *testing.F) {
	f.Add([]byte(lakeXML))
	f.Add([]byte(lakeJSON))
	f.Add([]byte(`<osm><way id="1"><nd ref="1"/></way><relation id="2"><member type="way" ref="1" role="outer"/><tag k="type" v="multipolygon"/></relation></osm>`))
	f.Add([]byte(`{"elements":[{"type":"relation","id":1,"members":[{"type":"way","ref":1,"role":"inner"}]}]}`))
	f.Add([]byte(`{"elements":[{"type":"way","id":1,"nodes":[1,2,1],"geometry":[{"lat":1,"lon":1},null,{"lat":1,"lon":1}]}]}`))
	f.Add([]byte(`<osm><bounds minlat="0" minlon="0" maxlat="1" maxlon="1"/><node id="-1" lat="0.5" lon="0.5" visible="false"/></osm>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Decode(data)
		if err != nil {
			return
		}
		for id, n := range d.Nodes {
			if n.ID != id || math.Abs(n.Lat) > 90 || math.Abs(n.Lon) > 180 {
				t.Fatalf("node %d: %+v", id, n)
			}
		}
		for _, r := range d.Relations {
			if IsArea(r) || len(r.Members) > 0 {
				_, _ = d.Multipolygon(r)
			}
		}
		_, _, _ = d.Centre()
	})
}
