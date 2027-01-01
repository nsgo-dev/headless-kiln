### Fixed

- `kiln cad` and `kiln review` no longer write triangles without area where a boolean, a bend or a loft grazed an edge (#3751 by @houko)
- `kiln texture -auto` and `kiln review` lift wood ends, panes and other surfaces that lie flush with another material apart by a hair, so they no longer flicker or warn of z-fighting (#3751 by @houko)
