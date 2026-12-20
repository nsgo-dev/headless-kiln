### Added

- Add `kiln icon -catalog`, which bakes one icon per item of an NSGo Game inventory catalog from `<id>` models in `-models` or a `-model-map`, writes each at its item's `asset:` icon path under `-out-dir` (or `icons/<id>.png`), reports items without a model as `icon-model-missing`, and with `-rewrite` fills in the catalog's empty icon references. (#2587 by @houko)
