### Added

- Add `kiln plan`, which checks a project's NSGo Game `assets.plan.yaml` against its files (missing targets and placeholders, targets of the wrong kind, duplicate or unused targets, kiln generator lines kiln cannot run) and with `-fulfil` runs its items' kiln generator lines, marking each item whose target it wrote `picked` and never running a paid, network or non-kiln generator. (#2615 by @houko)
