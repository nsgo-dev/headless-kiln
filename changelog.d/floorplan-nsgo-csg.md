### Added

- Add `kiln gen kit floorplan -engine nsgo`, which also writes the building as an NSGo Game scene that keeps the level editable as CSG: per storey and roof a combiner with a collider whose walls are box primitives with the doorways and windows as `subtract` boxes, slabs and trim unioned after the cuts, material files with the model's colours, and the stairs and furniture in `<stem>.props.glb`. (#2689 by @houko)
