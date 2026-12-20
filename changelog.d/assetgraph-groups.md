### Added

- Add `kiln assetgraph -groups`, which writes NSGo Game's asset groups manifest from the dependency graph as Unity Addressables groups a project (a group per root, a shared group per set of roots sharing files, root labels and `-group-label` rules), and `-groups-check`, which checks a manifest for files in no group or in two, groups past `-group-max` and, with `-platform wechat` or `douyin`, mini game packages past the delivery caps and the platform's limits. (#2611 by @houko)
