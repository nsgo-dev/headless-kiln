package gngeom

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"

// Write returns a copy of component comp with attribute name set, on domain d as data type dt, to value where sel is true, as Store Named Attribute and the setter nodes write it; the other node packages write through it.
func Write(comp gn.Component, name string, d gn.Domain, dt gn.DataType, sel, value *gn.Field) (gn.Component, error) {
	return write(comp, name, d, dt, sel, value)
}

// GeometryNode reads geometry input key and sets output key to what fn makes of each of its components.
func GeometryNode(x *gn.Exec, key string, fn func(c gn.Component) (gn.Component, error)) error {
	return geometryNode(x, key, fn)
}
