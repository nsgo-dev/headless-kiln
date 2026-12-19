// Package osm reads OpenStreetMap data from a file the user supplies, OSM XML (.osm) or Overpass API JSON (`[out:json]`), with its nodes, ways, relations and tags, assembles multipolygon rings, and projects coordinates onto a local tangent plane. It needs only the standard library and fetches nothing; PBF extracts need a protobuf decoder and are not read.
package osm

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
)

// MaxElements bounds the nodes, ways, relations, way node references and relation members of one file, so a file cannot ask for more memory than a city import could use.
const MaxElements = 1 << 24

// Formats of Data.Format.
const (
	FormatXML      = "osm-xml"
	FormatOverpass = "overpass-json"
)

// Node is a point with its tags.
type Node struct {
	ID       int64
	Lat, Lon float64
	Tags     map[string]string
}

// Way is an ordered list of node IDs; a closed way repeats its first node at the end.
type Way struct {
	ID    int64
	Nodes []int64
	Tags  map[string]string
}

// Closed reports whether the way ends where it starts and encloses an area, at least three distinct nodes.
func (w *Way) Closed() bool {
	return len(w.Nodes) >= 4 && w.Nodes[0] == w.Nodes[len(w.Nodes)-1]
}

// Member is one member of a relation: a node, way or relation by ID, with its role.
type Member struct {
	Type string // "node", "way" or "relation"
	Ref  int64
	Role string
}

// Relation is a group of members with tags, such as a multipolygon.
type Relation struct {
	ID      int64
	Members []Member
	Tags    map[string]string
}

// Bounds is the area a file says it covers, in degrees.
type Bounds struct {
	MinLat, MinLon, MaxLat, MaxLon float64
}

// Data is a decoded file: its nodes by ID, and its ways and relations in file order.
type Data struct {
	Format    string
	Bounds    *Bounds
	Nodes     map[int64]*Node
	Ways      []*Way
	Relations []*Relation
	ways      map[int64]*Way
	relations map[int64]*Relation
}

// Way returns the way with the ID, or nil when the file does not hold it.
func (d *Data) Way(id int64) *Way { return d.ways[id] }

// Relation returns the relation with the ID, or nil when the file does not hold it.
func (d *Data) Relation(id int64) *Relation { return d.relations[id] }

// Centre returns the middle of the file's bounds, or of its nodes' extent when it gives none, as latitude and longitude.
func (d *Data) Centre() (lat, lon float64, ok bool) {
	if b := d.Bounds; b != nil {
		return (b.MinLat + b.MaxLat) / 2, (b.MinLon + b.MaxLon) / 2, true
	}
	if len(d.Nodes) == 0 {
		return 0, 0, false
	}
	minLat, minLon := math.Inf(1), math.Inf(1)
	maxLat, maxLon := math.Inf(-1), math.Inf(-1)
	for _, n := range d.Nodes {
		minLat, maxLat = math.Min(minLat, n.Lat), math.Max(maxLat, n.Lat)
		minLon, maxLon = math.Min(minLon, n.Lon), math.Max(maxLon, n.Lon)
	}
	return (minLat + maxLat) / 2, (minLon + maxLon) / 2, true
}

// Decode reads OSM XML or Overpass JSON, telling them apart by their first character.
func Decode(data []byte) (*Data, error) {
	trimmed := bytes.TrimLeft(data, " \t\r\n\ufeff")
	if len(trimmed) == 0 {
		return nil, errors.New("osm: empty file")
	}
	switch trimmed[0] {
	case '<':
		return DecodeXML(trimmed)
	case '{':
		return DecodeJSON(trimmed)
	}
	return nil, errors.New("osm: not OSM XML or Overpass JSON (a .pbf extract needs converting to .osm first, as osmium cat does)")
}

func newData(format string) *Data {
	return &Data{Format: format, Nodes: map[int64]*Node{}, ways: map[int64]*Way{}, relations: map[int64]*Relation{}}
}

type counter struct{ n int }

func (c *counter) add(k int) error {
	c.n += k
	if c.n > MaxElements {
		return fmt.Errorf("osm: more than %d elements", MaxElements)
	}
	return nil
}

func (d *Data) addNode(n *Node) error {
	if math.IsNaN(n.Lat) || math.IsNaN(n.Lon) || math.Abs(n.Lat) > 90 || math.Abs(n.Lon) > 180 {
		return fmt.Errorf("osm: node %d: latitude %v and longitude %v are outside [-90, 90] and [-180, 180]", n.ID, n.Lat, n.Lon)
	}
	if d.Nodes[n.ID] != nil {
		return fmt.Errorf("osm: node %d appears twice", n.ID)
	}
	d.Nodes[n.ID] = n
	return nil
}

func (d *Data) addWay(w *Way) error {
	if d.ways[w.ID] != nil {
		return fmt.Errorf("osm: way %d appears twice", w.ID)
	}
	d.ways[w.ID] = w
	d.Ways = append(d.Ways, w)
	return nil
}

func (d *Data) addRelation(r *Relation) error {
	if d.relations[r.ID] != nil {
		return fmt.Errorf("osm: relation %d appears twice", r.ID)
	}
	for i, m := range r.Members {
		switch m.Type {
		case "node", "way", "relation":
		default:
			return fmt.Errorf("osm: relation %d member %d: type %q is not node, way or relation", r.ID, i+1, m.Type)
		}
	}
	d.relations[r.ID] = r
	d.Relations = append(d.Relations, r)
	return nil
}

func checkBounds(b *Bounds) error {
	for _, v := range []float64{b.MinLat, b.MinLon, b.MaxLat, b.MaxLon} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("osm: bounds are not finite")
		}
	}
	if b.MinLat > b.MaxLat || b.MinLon > b.MaxLon || math.Abs(b.MinLat) > 90 || math.Abs(b.MaxLat) > 90 || math.Abs(b.MinLon) > 180 || math.Abs(b.MaxLon) > 180 {
		return fmt.Errorf("osm: bounds %v,%v to %v,%v are not a latitude and longitude box", b.MinLat, b.MinLon, b.MaxLat, b.MaxLon)
	}
	return nil
}

// XML elements; attributes are read as strings so a bad number names its element.
type (
	xmlTag struct {
		K string `xml:"k,attr"`
		V string `xml:"v,attr"`
	}
	xmlObject struct {
		ID      string   `xml:"id,attr"`
		Visible string   `xml:"visible,attr"`
		Action  string   `xml:"action,attr"`
		Tags    []xmlTag `xml:"tag"`
	}
	xmlNode struct {
		xmlObject
		Lat string `xml:"lat,attr"`
		Lon string `xml:"lon,attr"`
	}
	xmlWay struct {
		xmlObject
		Nds []struct {
			Ref string `xml:"ref,attr"`
		} `xml:"nd"`
	}
	xmlRelation struct {
		xmlObject
		Members []struct {
			Type string `xml:"type,attr"`
			Ref  string `xml:"ref,attr"`
			Role string `xml:"role,attr"`
		} `xml:"member"`
	}
	xmlBounds struct {
		MinLat string `xml:"minlat,attr"`
		MinLon string `xml:"minlon,attr"`
		MaxLat string `xml:"maxlat,attr"`
		MaxLon string `xml:"maxlon,attr"`
	}
)

// deleted reports an object a JOSM file marks deleted or the API marks invisible, which a reader skips.
func (o *xmlObject) deleted() bool { return o.Action == "delete" || o.Visible == "false" }

func xmlTags(kind string, id int64, tags []xmlTag) (map[string]string, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	m := make(map[string]string, len(tags))
	for _, t := range tags {
		if _, dup := m[t.K]; dup {
			return nil, fmt.Errorf("osm: %s %d: tag %q appears twice", kind, id, t.K)
		}
		m[t.K] = t.V
	}
	return m, nil
}

func parseID(kind, s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("osm: %s id %q is not an integer", kind, s)
	}
	return id, nil
}

func parseDeg(kind string, id int64, name, s string) (float64, error) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("osm: %s %d: %s %q is not a number", kind, id, name, s)
	}
	return v, nil
}

// DecodeXML reads an OSM XML file, as the OSM API, JOSM, osmium and Overpass (`[out:xml]`) write it. Objects marked deleted or invisible are skipped, and elements other than bounds, node, way and relation are ignored.
func DecodeXML(data []byte) (*Data, error) {
	d := newData(FormatXML)
	dec := xml.NewDecoder(bytes.NewReader(data))
	var count counter
	depth := 0
	sawRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("osm: xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if t.Name.Local != "osm" {
					return nil, fmt.Errorf("osm: xml: root element is <%s>, want <osm>", t.Name.Local)
				}
				sawRoot = true
				depth++
				continue
			}
			if depth > 1 {
				return nil, fmt.Errorf("osm: xml: unexpected nested <%s>", t.Name.Local)
			}
			if err := decodeXMLElement(dec, &t, d, &count); err != nil {
				return nil, err
			}
		case xml.EndElement:
			depth--
		}
	}
	if !sawRoot {
		return nil, errors.New("osm: xml: no <osm> element")
	}
	return d, nil
}

func decodeXMLElement(dec *xml.Decoder, t *xml.StartElement, d *Data, count *counter) error {
	switch t.Name.Local {
	case "bounds":
		var b xmlBounds
		if err := dec.DecodeElement(&b, t); err != nil {
			return fmt.Errorf("osm: xml: bounds: %w", err)
		}
		var vals [4]float64
		for i, s := range []string{b.MinLat, b.MinLon, b.MaxLat, b.MaxLon} {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return fmt.Errorf("osm: xml: bounds value %q is not a number", s)
			}
			vals[i] = v
		}
		bb := &Bounds{MinLat: vals[0], MinLon: vals[1], MaxLat: vals[2], MaxLon: vals[3]}
		if err := checkBounds(bb); err != nil {
			return err
		}
		if d.Bounds == nil {
			d.Bounds = bb
		}
	case "node":
		var n xmlNode
		if err := dec.DecodeElement(&n, t); err != nil {
			return fmt.Errorf("osm: xml: node: %w", err)
		}
		if err := count.add(1); err != nil {
			return err
		}
		id, err := parseID("node", n.ID)
		if err != nil {
			return err
		}
		if n.deleted() {
			return nil
		}
		lat, err := parseDeg("node", id, "lat", n.Lat)
		if err != nil {
			return err
		}
		lon, err := parseDeg("node", id, "lon", n.Lon)
		if err != nil {
			return err
		}
		tags, err := xmlTags("node", id, n.Tags)
		if err != nil {
			return err
		}
		return d.addNode(&Node{ID: id, Lat: lat, Lon: lon, Tags: tags})
	case "way":
		var w xmlWay
		if err := dec.DecodeElement(&w, t); err != nil {
			return fmt.Errorf("osm: xml: way: %w", err)
		}
		if err := count.add(1 + len(w.Nds)); err != nil {
			return err
		}
		id, err := parseID("way", w.ID)
		if err != nil {
			return err
		}
		if w.deleted() {
			return nil
		}
		way := &Way{ID: id, Nodes: make([]int64, len(w.Nds))}
		for i, nd := range w.Nds {
			if way.Nodes[i], err = parseID(fmt.Sprintf("way %d node reference", id), nd.Ref); err != nil {
				return err
			}
		}
		if way.Tags, err = xmlTags("way", id, w.Tags); err != nil {
			return err
		}
		return d.addWay(way)
	case "relation":
		var r xmlRelation
		if err := dec.DecodeElement(&r, t); err != nil {
			return fmt.Errorf("osm: xml: relation: %w", err)
		}
		if err := count.add(1 + len(r.Members)); err != nil {
			return err
		}
		id, err := parseID("relation", r.ID)
		if err != nil {
			return err
		}
		if r.deleted() {
			return nil
		}
		rel := &Relation{ID: id, Members: make([]Member, len(r.Members))}
		for i, m := range r.Members {
			ref, err := parseID(fmt.Sprintf("relation %d member", id), m.Ref)
			if err != nil {
				return err
			}
			rel.Members[i] = Member{Type: m.Type, Ref: ref, Role: m.Role}
		}
		if rel.Tags, err = xmlTags("relation", id, r.Tags); err != nil {
			return err
		}
		return d.addRelation(rel)
	default:
		if err := dec.Skip(); err != nil {
			return fmt.Errorf("osm: xml: %s: %w", t.Name.Local, err)
		}
	}
	return nil
}

// JSON elements, as Overpass writes them with `out body`, `out meta` or `out geom`.
type (
	jsonDoc struct {
		Elements *[]jsonElement `json:"elements"`
		Bounds   *jsonBounds    `json:"bounds"`
	}
	jsonBounds struct {
		MinLat float64 `json:"minlat"`
		MinLon float64 `json:"minlon"`
		MaxLat float64 `json:"maxlat"`
		MaxLon float64 `json:"maxlon"`
	}
	jsonElement struct {
		Type     string            `json:"type"`
		ID       *int64            `json:"id"`
		Lat      *float64          `json:"lat"`
		Lon      *float64          `json:"lon"`
		Nodes    []int64           `json:"nodes"`
		Geometry []*jsonPoint      `json:"geometry"`
		Members  []jsonMember      `json:"members"`
		Tags     map[string]string `json:"tags"`
	}
	jsonPoint struct {
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	}
	jsonMember struct {
		Type string `json:"type"`
		Ref  int64  `json:"ref"`
		Role string `json:"role"`
	}
)

// DecodeJSON reads Overpass API JSON: an object whose elements list holds nodes, ways and relations. A way written with `out geom` places the nodes its geometry gives that the file does not list itself; other element types, such as area or count, are ignored.
func DecodeJSON(data []byte) (*Data, error) {
	var doc jsonDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("osm: json: %w", err)
	}
	if doc.Elements == nil {
		return nil, errors.New("osm: json: no elements list; want Overpass API JSON")
	}
	d := newData(FormatOverpass)
	if b := doc.Bounds; b != nil {
		bb := &Bounds{MinLat: b.MinLat, MinLon: b.MinLon, MaxLat: b.MaxLat, MaxLon: b.MaxLon}
		if err := checkBounds(bb); err != nil {
			return nil, err
		}
		d.Bounds = bb
	}
	var count counter
	// Geometry nodes join after every listed node, so a node the file lists keeps its own tags.
	type geomNode struct {
		way int64
		id  int64
		p   jsonPoint
	}
	var geom []geomNode
	for i, e := range *doc.Elements {
		if e.Type != "node" && e.Type != "way" && e.Type != "relation" {
			continue
		}
		if e.ID == nil {
			return nil, fmt.Errorf("osm: json: element %d (%s) has no id", i+1, e.Type)
		}
		id := *e.ID
		if err := count.add(1 + len(e.Nodes) + len(e.Members)); err != nil {
			return nil, err
		}
		switch e.Type {
		case "node":
			if e.Lat == nil || e.Lon == nil {
				return nil, fmt.Errorf("osm: json: node %d has no lat and lon", id)
			}
			if err := d.addNode(&Node{ID: id, Lat: *e.Lat, Lon: *e.Lon, Tags: nonEmpty(e.Tags)}); err != nil {
				return nil, err
			}
		case "way":
			if len(e.Geometry) > 0 {
				if len(e.Geometry) != len(e.Nodes) {
					return nil, fmt.Errorf("osm: json: way %d has %d geometry points for %d nodes", id, len(e.Geometry), len(e.Nodes))
				}
				for k, p := range e.Geometry {
					if p != nil {
						geom = append(geom, geomNode{way: id, id: e.Nodes[k], p: *p})
					}
				}
			}
			if err := d.addWay(&Way{ID: id, Nodes: e.Nodes, Tags: nonEmpty(e.Tags)}); err != nil {
				return nil, err
			}
		case "relation":
			rel := &Relation{ID: id, Tags: nonEmpty(e.Tags), Members: make([]Member, len(e.Members))}
			for k, m := range e.Members {
				rel.Members[k] = Member(m)
			}
			if err := d.addRelation(rel); err != nil {
				return nil, err
			}
		}
	}
	for _, g := range geom {
		if d.Nodes[g.id] != nil {
			continue
		}
		if err := d.addNode(&Node{ID: g.id, Lat: g.p.Lat, Lon: g.p.Lon}); err != nil {
			return nil, fmt.Errorf("%w (in way %d's geometry)", err, g.way)
		}
	}
	return d, nil
}

func nonEmpty(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return m
}
