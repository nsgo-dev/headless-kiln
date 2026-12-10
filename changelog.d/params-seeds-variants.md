### Added

- Add `params:`, `seed:` and number expressions with seeded `rand`, `randint` and `jitter` to sculpt and assembly files, set with `-param` and `-seed`. (#161 by @houko)
- Add build jobs to `kiln batch` that sweep `matrix` params and `seeds` into named outputs and a `variants.json` manifest, built side by side with `-workers`. (#161 by @houko)
- Let `kiln check` take several files or a directory and report them together. (#161 by @houko)
- Add the `batch` format to `kiln spec` and `kiln schema`. (#161 by @houko)

### Changed

- Apply an assembly part's `params` to `sculpt` parts too, and an assembly's `seed` to its sculpt parts. (#161 by @houko)
- Decode `kiln batch` files strictly, so a misspelt key is an error. (#161 by @houko)
