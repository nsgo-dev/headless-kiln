### Added

- Report an input that is an unfetched Git LFS pointer, from any command, by its path, oid and size with the `git lfs pull --include` that fetches it instead of a decode error, and list every pointer in `kiln assetgraph` with the files and roots that reference it (`lfs-pointer`), failing on referenced ones with `-lfs`; `kiln assetgraph` also writes `-report junit|sarif`. (#2582 by @houko)
