### Fixed

- Geometry Nodes' Import OBJ node keeps an OBJ file's n-gons and face order, splits objects only at `o` statements, numbers each object's vertices in the order the file lists them and stores the file's normals as Blender does, matching Blender's output (#3168 by @houko)
- Geometry Nodes' UV Tangent node gives each corner of a quad its MikkTSpace tangent, as Blender does, rather than the tangent of one of the quad's triangles (#3168 by @houko)
