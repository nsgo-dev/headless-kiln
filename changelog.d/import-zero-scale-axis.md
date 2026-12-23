### Fixed

- `.blend`, USD, Collada, Alembic and 3MF import keep a scale of 0 on an axis an object or bone is flattened along, as Blender does, instead of reading the transform as its translation with a scale of 1 (#3075 by @houko)
