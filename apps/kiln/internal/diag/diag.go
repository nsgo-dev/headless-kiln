// Package diag holds the diagnostics every kiln stage reports: one finding with a severity, a stable code, the stage that found it, and where it is in the file.
package diag

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// Severities. An error makes a command exit 1; a warning or info never does.
const (
	Error   = "error"
	Warning = "warning"
	Info    = "info"
)

// Stages, the step of the pipeline that produced a diagnostic.
const (
	StageSchema  = "schema"
	StageParse   = "parse"
	StageLint    = "lint"
	StageBuild   = "build"
	StageScene   = "scene"
	StageAnim    = "anim"
	StageSweep   = "sweep"
	StageInspect = "inspect"
	StageRender  = "render"
	StageBake    = "bake"
	StageMesh    = "mesh"
	StageExport  = "export"
	StageCompare = "compare"
	StageFit     = "fit"
	StageCAD     = "cad"
)

// Codes. A code is a stable kebab-case id that agents and tests match on; its meaning never changes once released.
const (
	// schema and parse
	CodeSchema = "schema"
	CodeParse  = "parse"

	// document-level lint
	CodeRadiansExpected   = "radians-expected"
	CodeZIsDrawOrder      = "z-is-draw-order"
	CodeRotationIs2D      = "rotation-is-2d"
	CodeCSGFirstOpIgnored = "csg-first-op-ignored"
	CodeCSGDisjointUnion  = "csg-disjoint-union"
	CodePolygonWinding    = "polygon-winding"
	CodeScaledParent      = "scaled-parent"
	CodeUnrenderedField   = "unrendered-field"
	CodeExtraShadowLight  = "extra-shadow-light"
	CodeParticlesIdle     = "particles-idle"
	CodeCameraUnknown     = "camera-unknown" // -camera names no camera object

	// build
	CodeBuildFailed         = "build-failed"
	CodeCSGFailed           = "csg-failed"
	CodeMissingAsset        = "missing-asset"
	CodeLFSPointer          = "lfs-pointer"
	CodeAssetUngrouped      = "asset-ungrouped"
	CodeAssetInTwoGroups    = "asset-in-two-groups"
	CodeGroupTooLarge       = "group-too-large"
	CodeSubpackageTooLarge  = "subpackage-too-large"
	CodeSubpackageInvalid   = "subpackage-invalid"
	CodeObjectSkipped       = "object-skipped"
	CodeModelDroppedContent = "model-dropped-content"
	CodeModelConverted      = "model-material-converted"
	// linked assets, kiln link
	CodeLinkOverride = "link-override"
	CodeLinkCycle    = "link-cycle"

	// scene, checked on the built scene
	CodeNoCamera     = "no-camera"
	CodeNoLights     = "no-lights"
	CodeOutsideView  = "outside-view"
	CodeBehindCamera = "behind-camera"
	CodeTooSmall     = "too-small"
	CodeCameraInside = "camera-inside"
	CodeFloatingPart = "floating-part"
	CodeSunkPart     = "sunk-part"
	CodeInWall       = "in-wall"
	CodeOverlap      = "overlap"
	CodeCoarseShadow = "coarse-shadow"
	CodeLampGlint    = "lamp-glint" // a light inside a lamp shows in a smooth surface as a spot of its own
	// skins, checked on the built scene
	CodeSkinWeightsInvalid    = "skin-weights-invalid"
	CodeSkinJointUnweighted   = "skin-joint-unweighted"
	CodeSkinInfluencesDropped = "skin-influences-dropped"
	CodeSkinVertexUnweighted  = "skin-vertex-unweighted"
	CodeSkinWeightBleed       = "skin-weight-bleed"
	CodeSkinJointOutside      = "skin-joint-outside"

	// animation: the cutscene and its animation files against the scene
	CodeAnimParse         = "anim-parse"
	CodeAnimSceneMismatch = "anim-scene-mismatch"
	CodeAnimNodeMissing   = "anim-node-missing"
	CodeAnimBadProp       = "anim-bad-prop"
	CodeAnimRejected      = "anim-rejected"
	CodeAnimUnsupported   = "anim-unsupported"
	CodeKeysInvalid       = "keys-invalid"
	CodeIKChainBroken     = "ik-chain-broken"
	CodeIKTargetInChain   = "ik-target-in-chain"
	CodeScaledJoint       = "scaled-joint"
	CodePivotOffAxis      = "pivot-off-axis"
	CodeRetargetUnmapped  = "retarget-unmapped"
	CodeRetargetDropped   = "retarget-dropped-channel"

	// sweep over every frame
	CodeIKUnreachable   = "ik-unreachable"
	CodeIKNearLimit     = "ik-near-limit"
	CodeIKFlip          = "ik-flip"
	CodeIKError         = "ik-error"
	CodeLoopSeam        = "loop-seam"
	CodeNoFootContact   = "no-foot-contact"
	CodeRunBentLegs     = "run-bent-legs"
	CodeWeaponClips     = "weapon-clips"
	CodeCycleSeam       = "cycle-seam"
	CodeExtrapolateHeld = "extrapolate-held"
	// per-frame spatial checks, opt-in through kiln check -anim-contacts
	CodeAnimIntersect      = "anim-intersect"
	CodeAnimBelowGround    = "anim-below-ground"
	CodeAnimSlide          = "anim-slide"
	CodeAnimPop            = "anim-pop"
	CodeSkinCollapse       = "skin-collapse"
	CodeSkinSelfIntersect  = "skin-self-intersect"
	CodeClothSelfIntersect = "cloth-self-intersect"
	CodeClothIntersect     = "cloth-intersect"
	CodeClothStretched     = "cloth-stretched"
	CodeSoftBodyCollapsed  = "softbody-collapsed"
	// per-frame limb clearance of a rig's clips, opt-in through kiln check -anim-penetration
	CodeAnimPenetration = "anim-penetration"

	// render
	CodeEmptyRender        = "empty-render"
	CodeBlankRender        = "blank-render"
	CodeProbesBaked        = "probes-baked"
	CodeProbeBakeFailed    = "probe-bake-failed"
	CodePanoramaOrtho      = "panorama-ortho"
	CodePanoramaFOVIgnored = "panorama-fov-ignored"
	CodeDOFDropped         = "dof-dropped"
	CodeSamplesToSpare     = "samples-to-spare"

	// bake
	CodeBakeNoStatic = "bake-no-static"
	CodeBakeNoLight  = "bake-no-light"
	CodeBakeFailed   = "bake-failed"
	// kiln bakemaps, kiln lightbake
	CodeBakeInputIgnored     = "bake-input-ignored"
	CodeBakeUVCoverageLow    = "bake-uv-coverage-low"
	CodeBakeRaysMissed       = "bake-rays-missed"
	CodeBakeSkinTransferFail = "bake-skin-transfer-failed"
	// kiln uv -pack
	CodeUVOverlap = "uv-overlap"
	// kiln tintmask
	CodeTintNoUV           = "tint-part-no-uv"
	CodeTintRegionOverlap  = "tint-region-overlap"
	CodeTintColorUnmatched = "tint-color-unmatched"
	CodeTintBaseClipped    = "tint-base-clipped"
	// kiln project
	CodeProjectUnseen       = "project-unseen"
	CodeProjectRegistration = "project-registration"

	// game asset budget / readiness checks
	CodeBudgetExceeded       = "budget-exceeded"
	CodeAssetMissingUV       = "asset-missing-uv"
	CodeAssetNotWatertight   = "asset-not-watertight"
	CodeAssetNotGrounded     = "asset-not-grounded"
	CodeTexelDensitySpread   = "texel-density-spread"
	CodePBRAlbedoRange       = "pbr-albedo-range"
	CodePBRMetallicRange     = "pbr-metallic-range"
	CodePBRDuplicateEmissive = "pbr-duplicate-emissive"
	// game-readiness checks of a platform profile, through kiln check -budget
	CodeAssetDuplicateMaterials = "asset-duplicate-materials"
	CodeAssetUnappliedTransform = "asset-unapplied-transform"
	CodeAssetUVBounds           = "asset-uv-bounds"
	CodeAssetTopology           = "asset-topology"
	CodeAssetSkinWeights        = "asset-skin-weights"
	// lightmap UV checks at a target lightmap resolution, through kiln check -lightmap-res
	CodeLightmapUVMissing    = "lightmap-uv-missing"
	CodeLightmapUVGutter     = "lightmap-uv-gutter"
	CodeLightmapUVOverlap    = "lightmap-uv-overlap"
	CodeLightmapUVOutside    = "lightmap-uv-outside"
	CodeLightmapUVSmallChart = "lightmap-uv-small-chart"
	// light-leak checks of a baked lightmap, through kiln lightbake -leaks
	CodeLightmapLeak         = "lightmap-leak"
	CodeLightmapStraddle     = "lightmap-straddle"
	CodeLightmapUndersampled = "lightmap-undersampled"
	// style lock: a colour the file writes that its palette does not hold
	CodePaletteColor = "palette-color"
	// geometric checks on the built model, opt-in through kiln check flags
	CodePartsIntersect    = "parts-intersect"
	CodeClearanceTooSmall = "clearance-too-small"
	CodeWallTooThin       = "wall-too-thin"
	// 3D-printability checks against a process, through kiln check -print
	CodePrintNotWatertight = "print-not-watertight"
	CodePrintNeedsSupport  = "print-needs-support"
	CodePrintBridgeTooLong = "print-bridge-too-long"
	CodePrintHoleTooSmall  = "print-hole-too-small"
	CodePrintPinTooThin    = "print-pin-too-thin"
	CodePrintTooLarge      = "print-too-large"
	// game collision checks of a model's collision nodes against its visual mesh, through kiln check
	CodeColliderMissesMesh  = "collider-misses-mesh"
	CodeColliderOvershoots  = "collider-overshoots"
	CodeColliderCoverageLow = "collider-coverage-low"
	// a convex collider with more vertices than game engines take, through kiln hull
	CodeColliderTooDense = "collider-too-dense"
	// coplanar overlaps of different drawn primitives, which z-fight, through kiln check
	CodeCoplanarOverlap = "coplanar-overlap"
	// hard edges without a bevel, a hint of kiln check
	CodeEdgesSharp = "edges-sharp"
	// engine asset naming, through kiln namelint
	CodeNameMissing           = "name-missing"
	CodeNameInvalidChar       = "name-invalid-char"
	CodeNameTooLong           = "name-too-long"
	CodeNameDuplicate         = "name-duplicate"
	CodeNamePrefix            = "name-prefix"
	CodeNameCase              = "name-case"
	CodeNameTextureSuffix     = "name-texture-suffix"
	CodeNameTextureColorSpace = "name-texture-color-space"
	CodeNameNodePath          = "name-node-path"

	// mesh modifiers and mesh export
	CodeMeshModifierUnsupported = "mesh-modifier-unsupported"
	CodeExportAttributeDropped  = "export-attribute-dropped"
	CodeExportNotSolid          = "export-not-solid"
	CodeExportAnimDropped       = "export-anim-dropped"
	// kiln boolean of a base, or kiln destruct of a prop, with surfaces that enclose nothing
	CodeBooleanSurfaceDropped = "boolean-surface-dropped"
	// kiln boolean of models whose overlapping parts could not be joined
	CodeBooleanPartsOverlap = "boolean-parts-overlap"
	// kiln destruct of a prop whose overlapping parts could not be fractured as one solid
	CodeDestructPartsOverlap = "destruct-parts-overlap"
	// kiln chip found no edge to chip
	CodeChipNone = "chip-none"
	// kiln sprite of a model whose clips no flag plays
	CodeSpriteClipUnplayed = "sprite-clip-unplayed"
	// kiln texture of a layer whose one value never fills its mask
	CodeTextureLayerThin = "texture-layer-thin"
	CodeTextureAsUnused  = "texture-as-unused"
	// kiln review -at of a name the model does not have
	CodeReviewAtUnknown = "review-at-unknown"
	// -meshopt and -meshopt-khr on kiln glbopt and kiln export
	CodeMeshoptUnused = "meshopt-unused"

	// meshclean
	CodeMeshcleanOpen = "meshclean-open" // a repair that fills holes left edges open
	// kiln mirror, meshmirror, symmetrize and meshsymmetry on a skinned mesh
	CodeMirrorBonesUnpaired = "mirror-bones-unpaired"
	// kiln mesh and kiln bakemaps -lods
	CodeLODSkipped      = "lod-skipped"
	CodePartsUnmatched  = "parts-unmatched" // a kiln parts filter pattern names no part
	CodeLODTargetMissed = "lod-target-missed"
	// kiln lodgen
	CodeLODThinPart    = "lod-thin-part"
	CodeLODLevelsClose = "lod-levels-close"
	// -visible-from on kiln mesh, hlod and lodgen
	CodeVisibleNoneSeen = "visible-none-seen"
	CodeVisibleAllSeen  = "visible-all-seen"
	// kiln meshdirtskirt
	CodeSkirtNoContact = "skirt-no-contact"
	CodeSkirtOffGround = "skirt-off-ground"
	// kiln rig
	CodeRigFitFailed          = "rig-fit-failed"
	CodeRigLandmarkEstimated  = "rig-landmark-estimated"
	CodeRigFaceBoneSkipped    = "rig-face-bone-skipped"
	CodeRigOrientationSuspect = "rig-orientation-suspect"
	CodeVRMUnsupported        = "vrm-unsupported"
	CodeVRMPoseTorn           = "vrm-pose-torn"
	CodeVRMNotTPose           = "vrm-not-t-pose"

	// sculpt
	CodeSculptColorTextureSkipped = "sculpt-color-texture-skipped"
	CodeSculptColorTextureSize    = "sculpt-color-texture-size"
	CodeSculptThinFeature         = "sculpt-thin-feature"
	CodeSculptColorBlendIgnored   = "sculpt-color-blend-ignored"
	CodeSculptEmptyGroup          = "sculpt-empty-group"
	CodeSculptKeyIgnored          = "sculpt-key-ignored"
	CodeSculptMirrorBone          = "sculpt-mirror-bone"
	CodeSculptBandBone            = "sculpt-band-bone"
	CodeSculptBoxRound            = "sculpt-box-round"
	CodeSculptMemberCut           = "sculpt-member-cut"
	CodeSculptOrder               = "sculpt-order"
	CodeSculptResolutionLowered   = "sculpt-resolution-lowered"
	CodeSculptPartLost            = "sculpt-part-lost"
	CodeSculptFootFloats          = "sculpt-foot-floats"
	CodeSculptCoverHidden         = "sculpt-cover-hidden"
	CodeSculptShellEmpty          = "sculpt-shell-empty"
	CodeSculptPaintUnused         = "sculpt-paint-unused"
	CodeSculptPaintGap            = "sculpt-paint-gap"
	CodeSculptFragment            = "sculpt-fragment"
	CodeSculptPrimitiveBuried     = "sculpt-primitive-buried"
	CodeSculptCutUnused           = "sculpt-cut-unused"
	CodeSculptSharpUnused         = "sculpt-sharp-unused"
	CodeSculptDetailUndersampled  = "sculpt-detail-undersampled"
	CodeSculptDetailUnbaked       = "sculpt-detail-unbaked"
	CodeSculptDraftDetail         = "sculpt-draft-detail"
	CodeSculptNormalMapMiss       = "sculpt-normal-map-miss"
	CodeSculptNormalMapCoarse     = "sculpt-normal-map-coarse"
	CodeSculptShapeNoEffect       = "sculpt-shape-no-effect"
	CodeSculptShapeUnmatched      = "sculpt-shape-unmatched"
	CodeSculptShapeSelfIntersect  = "sculpt-shape-self-intersect"
	CodeSculptShapeDropped        = "sculpt-shape-dropped"
	CodeSculptFurDropped          = "sculpt-fur-dropped"
	CodeMeshFurDropped            = "mesh-fur-dropped"

	// lip sync
	CodeLipUnreadText = "lip-unread-text"

	// assembly
	CodeAssemblyHideUnmatched = "assembly-hide-unmatched"

	// shape key sets
	CodeShapeSetMissing   = "shape-set-missing"
	CodeShapeSetMisnamed  = "shape-set-misnamed"
	CodeShapeBlendSkipped = "shape-blend-skipped"
	CodeShapeDeltas       = "shape-deltas"
	CodeShapePoseUnused   = "shape-pose-unused"
	CodeShapeNoOffsets    = "shape-no-offsets"
	CodeShapePaintedFace  = "shape-painted-face"
	CodeShapeOffHead      = "shape-off-head"

	// toon parts
	CodeToonMaterialUnsure = "toon-material-unsure"

	// hair parts
	CodeHairViewsMismatch = "hair-views-mismatch"

	// reference comparison
	CodeReferenceInvalid = "reference-invalid"
	CodeReferenceMask    = "reference-mask"
	CodeReferenceClipped = "reference-clipped"

	// fitting to references
	CodeFitParamAtBound    = "fit-param-at-bound"
	CodeFitParamUnobserved = "fit-param-unobserved"
	CodeFitNoImprovement   = "fit-no-improvement"

	// cad
	CodeCADExpr         = "cad-expr"
	CodeCADRef          = "cad-ref"
	CodeCADGeometry     = "cad-geometry"
	CodeCADNonManifold  = "cad-non-manifold"
	CodeCADNoEffect     = "cad-no-effect"
	CodeCADBevelClamped = "cad-bevel-clamped"
	CodeCADEdgesSkipped = "cad-edges-skipped"
	CodeCADJointsBare   = "cad-joints-bare"
	CodeCADCovered      = "cad-covered"

	// localized text
	CodeLocalizeOverflow      = "localize-overflow"
	CodeLocalizeMissingString = "localize-missing-string"
	CodeLocalizeMissingGlyph  = "localize-missing-glyph"
	// kiln localize -a11y
	CodeLocalizeLowContrast    = "localize-low-contrast"
	CodeLocalizeLowContrastCVD = "localize-low-contrast-cvd"
	CodeLocalizeTextTooSmall   = "localize-text-too-small"
	// kiln localize -manifest
	CodeLocalizeAssetMissing = "localize-asset-missing"
	CodeLocalizeAssetOrphan  = "localize-asset-orphan"

	// store art
	CodeStoreArtRule     = "store-art-rule"
	CodeStoreArtSafeArea = "store-art-safe-area"
	CodeStoreShotsRule   = "store-shots-rule"

	// card faces, kiln cardface
	CodeCardfaceOverflow      = "cardface-overflow"
	CodeCardfaceArtMissing    = "cardface-art-missing"
	CodeCardfaceMissingString = "cardface-missing-string"
	CodeCardfaceMissingGlyph  = "cardface-missing-glyph"
	CodeCardfaceUnknownCard   = "cardface-unknown-card"

	// dismemberment, kiln dismember
	CodeDismemberWeakBoundary = "dismember-weak-boundary"
	CodeDismemberNonManifold  = "dismember-non-manifold"
	CodeDismemberCapOpen      = "dismember-cap-open"

	// image fonts, kiln fontatlas -image
	CodeFontatlasEmptyCell    = "fontatlas-empty-cell"
	CodeFontatlasGlyphCount   = "fontatlas-glyph-count"
	CodeFontatlasCellOverflow = "fontatlas-cell-overflow"
	CodeFontatlasSoftAlpha    = "fontatlas-soft-alpha"

	// connected room worlds, kiln world
	CodeWorldLayoutFailed    = "world-layout-failed"
	CodeWorldDoorBlocked     = "world-door-blocked"
	CodeWorldKeyUnreachable  = "world-key-unreachable"
	CodeWorldRoomUnreachable = "world-room-unreachable"

	// platformer reachability, kiln jumpcheck
	CodeJumpUnreachable  = "jump-unreachable"
	CodeJumpTrap         = "jump-trap"
	CodeJumpSoftlock     = "jump-softlock"
	CodeJumpStartInvalid = "jump-start-invalid"
	CodeJumpBudget       = "jump-budget-exhausted"

	// bullet patterns, kiln bullets
	CodeBulletsUndodgeable = "bullets-undodgeable"
	CodeBulletsOutOfReach  = "bullets-out-of-reach"
	CodeBulletsOverBudget  = "bullets-over-budget"

	// enemy wave schedules, kiln spawnwaves
	CodeSpawnNoEntrance      = "spawn-no-entrance"
	CodeSpawnEntranceBlocked = "spawn-entrance-blocked"
	CodeSpawnNoGoal          = "spawn-no-goal"
	CodeSpawnUnreachableGoal = "spawn-unreachable-goal"
	CodeSpawnOverMaxLive     = "spawn-over-maxlive"
	CodeSpawnUnusedEntrance  = "spawn-unused-entrance"

	// on-screen touch controls, kiln touchkit
	CodeTouchkitSmallTarget  = "touchkit-small-target"
	CodeTouchkitOverlap      = "touchkit-overlap"
	CodeTouchkitOutsideSafe  = "touchkit-outside-safe"
	CodeTouchkitUnregistered = "touchkit-unregistered"

	// virtual cameras, kiln vcams
	CodeVCamZoneTooSmall  = "vcam-zone-too-small"
	CodeVCamTriggerTie    = "vcam-trigger-tie"
	CodeVCamZoneUnreached = "vcam-zone-unreached"

	// projected decal set dressing, kiln decals
	CodeDecalRuleEmpty       = "decal-rule-empty"
	CodeDecalImpactNoSurface = "decal-impact-no-surface"

	// gameplay cue sets, kiln cues
	CodeCueMissingSource = "cue-missing-source"
	CodeCueUnmappedTag   = "cue-unmapped-tag"
	CodeCueFlashHazard   = "cue-flash-hazard"
	CodeCueShakeStrong   = "cue-shake-strong"

	// Aseprite tag state machines, kiln aseprite import -states
	CodeAsepriteStatesUnmappedTag = "aseprite-states-unmapped-tag"
	CodeAsepriteStatesNoIdle      = "aseprite-states-no-idle"
	CodeAsepriteStatesOneShot     = "aseprite-states-one-shot"
	CodeAsepriteStatesStuck       = "aseprite-states-stuck"

	// sound-effect captions, kiln audiopack -captions
	CodeCaptionMissing      = "caption-missing"
	CodeCaptionDerived      = "caption-derived"
	CodeCaptionTooLong      = "caption-too-long"
	CodeCaptionLoopInterval = "caption-loop-interval"
	CodeCaptionDuplicateKey = "caption-duplicate-key"
	CodeCaptionUnused       = "caption-unused"

	// mixer bus layouts, kiln audiopack -buses
	CodeAudioBusUnassigned  = "audio-bus-unassigned"
	CodeAudioBusSpread      = "audio-bus-spread"
	CodeAudioBusNoDuck      = "audio-bus-no-duck"
	CodeAudioBusEffectRange = "audio-bus-effect-range"

	// NSGo Game sound zones, kiln acoustics -engine nsgo
	CodeAcousticsZoneOverlap      = "acoustics-zone-overlap"
	CodeAcousticsSendBusUndefined = "acoustics-send-bus-undefined"
	CodeAcousticsRT60Range        = "acoustics-rt60-range"

	// NSGo Game data layers, kiln export -level nsgo -data-layers
	CodeLevelDataLayerEmpty   = "level-data-layer-empty"
	CodeLevelDataLayerOverlap = "level-data-layer-overlap"

	// NSGo Game world partition, kiln export -level nsgo -partition and kiln partition -engine nsgo
	CodeLevelPartitionCellObjects = "level-partition-cell-objects"
	CodeLevelPartitionCellBudget  = "level-partition-cell-budget"

	// match-3 tile art and levels, kiln matchset
	CodeMatchsetColorsConfusable = "matchset-colors-confusable"
	CodeMatchsetLevelTooHard     = "matchset-level-too-hard"
	CodeMatchsetLevelTooEasy     = "matchset-level-too-easy"

	// sprite flipbooks from frames, kiln spriteframes
	CodeSpriteframesLoopSeam    = "spriteframes-loop-seam"
	CodeSpriteframesKeyResidue  = "spriteframes-key-residue"
	CodeSpriteframesAnchorDrift = "spriteframes-anchor-drift"

	// gameplay colour sets, kiln palettecheck
	CodePaletteConfusable  = "palette-confusable"
	CodePaletteLowContrast = "palette-low-contrast"

	// fighting-game move lists, kiln movelist
	CodeMovelistNoFramedata     = "movelist-no-framedata"
	CodeMovelistFramedataUnused = "movelist-framedata-unused"
	CodeMovelistShadowed        = "movelist-shadowed"

	// loot tables, kiln loottable
	CodeLoottableItemUnknown = "loottable-item-unknown"
	CodeLoottableWeight      = "loottable-weight"
	CodeLoottableRarity      = "loottable-rarity"
	CodeLoottableRateOutside = "loottable-rate-outside"
	CodeLoottablePityLimit   = "loottable-pity-limit"

	// racing lines, kiln raceline
	CodeRacelineNarrow = "raceline-narrow"

	// grid placement footprints, kiln footprint
	CodeFootprintEmpty        = "footprint-empty"
	CodeFootprintTooLarge     = "footprint-too-large"
	CodeFootprintPivotOutside = "footprint-pivot-outside"
	CodeFootprintDoorEnclosed = "footprint-door-enclosed"

	// RTS grids, kiln rtsmap
	CodeRtsmapStartBlocked = "rtsmap-start-blocked"
	CodeRtsmapSteepStep    = "rtsmap-steep-step"

	// 2D sprite lighting maps, kiln texspritelight
	CodeSpritelightFlatNormals = "spritelight-flat-normals"
	CodeSpritelightGreenUp     = "spritelight-green-up"

	// inventory icons, kiln icon -catalog
	CodeIconModelMissing = "icon-model-missing"
	CodeIconCatalogURI   = "icon-catalog-uri"

	// floor without liquids, kiln spawns, patrol, navlink, vcams and minimap
	CodeLiquidNoFloor = "liquid-no-floor"

	// 2D navigation meshes, kiln tilemap and kiln spritephysics -navmesh
	CodeNavmeshEmpty   = "navmesh-empty"
	CodeNavmeshIslands = "navmesh-islands"

	// NSGo Game navigation meshes, kiln navmesh -engine nsgo
	CodeNavmeshNSGo = "navmesh-nsgo"

	// chunked tile maps, kiln tilemap -chunks
	CodeTilemapChunkEmpty = "tilemap-chunk-empty"

	// runtime quality tiers, kiln budgetfit -quality-config
	CodeQualityNoPresetFits     = "quality-no-preset-fits"
	CodeQualityPresetOverBudget = "quality-preset-over-budget"

	// NSGo Game asset work plans, kiln plan
	CodePlanTargetMissing      = "plan-target-missing"
	CodePlanPlaceholderMissing = "plan-placeholder-missing"
	CodePlanKindMismatch       = "plan-kind-mismatch"
	CodePlanTargetUnused       = "plan-target-unused"
	CodePlanDuplicateTarget    = "plan-duplicate-target"
	CodePlanGeneratorUnknown   = "plan-generator-unknown"
	CodePlanGeneratorOutput    = "plan-generator-output"
	CodePlanFulfilFailed       = "plan-fulfil-failed"

	// game fur, kiln fur
	CodeFurOverBudget   = "fur-over-budget"
	CodeFurCountClamped = "fur-count-clamped"
	CodeFurUnmapped     = "fur-unmapped"

	// parallax layers, kiln parallax
	CodeParallaxLayerEmpty  = "parallax-layer-empty"
	CodeParallaxLayerFaster = "parallax-layer-faster"

	// palette swatches, kiln swatch
	CodeSwatchTextureFlattened = "swatch-texture-flattened"
	// material atlases, kiln atlas
	CodeAtlasTilingSmeared = "atlas-tiling-smeared"
	// crowd variants, kiln crowd
	CodeCrowdColorsKept    = "crowd-colors-kept"
	CodeCrowdLockUnmatched = "crowd-lock-unmatched"
)

// Diagnostic is one finding. Its JSON form is part of kiln's machine output: fields are only added, never renamed.
type Diagnostic struct {
	Severity string   `json:"severity"` // Error, Warning or Info
	Code     string   `json:"code"`     // one of the Code constants
	Stage    string   `json:"stage"`    // one of the Stage constants
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`   // 1-based, 0 when unknown
	Column   int      `json:"column,omitempty"` // 1-based, 0 when unknown
	Field    string   `json:"field,omitempty"`  // loaderr path, e.g. layers[0].objects[3].csg.radius or tracks[2].clips[0].pole
	Object   string   `json:"object,omitempty"` // object id the finding is about
	Frames   [][2]int `json:"frames,omitempty"` // merged 1-based inclusive frame ranges, for sweep diagnostics
	Message  string   `json:"message"`
	Fix      string   `json:"fix,omitempty"`
	Suggest  *Suggest `json:"suggest,omitempty"`
}

// Suggest is a concrete edit that resolves a diagnostic: move Object by PosDelta (metres, parent space of the object's rest pose).
type Suggest struct {
	Object   string     `json:"object"`
	PosDelta [3]float32 `json:"posDelta"`
}

// FromLoadErr returns err as an error-severity diagnostic when err's chain holds a *loaderr.Error, keeping its file, position, field and fix. The code follows the stage: CodeSchema for StageSchema, CodeAnimParse for StageAnim, CodeParse for every other stage; a caller that needs another code sets it on the result.
func FromLoadErr(err error, stage string) (Diagnostic, bool) {
	e, ok := loaderr.As(err)
	if !ok {
		return Diagnostic{}, false
	}
	code := CodeParse
	switch stage {
	case StageSchema:
		code = CodeSchema
	case StageAnim:
		code = CodeAnimParse
	}
	msg := e.Problem
	switch {
	case msg != "":
	case e.Err != nil:
		msg = e.Err.Error()
	default:
		msg = "invalid value"
	}
	if e.Expected != "" {
		msg += "; expected " + e.Expected
	}
	return Diagnostic{
		Severity: Error,
		Code:     code,
		Stage:    stage,
		File:     e.File,
		Line:     e.Line,
		Column:   e.Column,
		Field:    e.Field,
		Message:  msg,
		Fix:      e.Fix,
	}, true
}

// Locate sets d's line and column from where d.Field is in data, a YAML or JSON document, when d has a field and no line yet. A field missing from data resolves to its nearest enclosing value, as loaderr.FindField does.
func (d *Diagnostic) Locate(data []byte) {
	if d.Line != 0 || d.Field == "" || data == nil {
		return
	}
	d.Line, d.Column = loaderr.FindField(data, d.Field)
}

// String returns d as one line of text, "file:line:col: severity code: message [frames a-b,c]; fix: F", leaving out the position parts that are unknown.
func (d Diagnostic) String() string {
	var b strings.Builder
	if d.File != "" || d.Line > 0 {
		if d.File != "" {
			b.WriteString(d.File)
		} else {
			b.WriteString("<input>")
		}
		if d.Line > 0 {
			b.WriteByte(':')
			b.WriteString(strconv.Itoa(d.Line))
			if d.Column > 0 {
				b.WriteByte(':')
				b.WriteString(strconv.Itoa(d.Column))
			}
		}
		b.WriteString(": ")
	}
	b.WriteString(d.Severity)
	b.WriteByte(' ')
	b.WriteString(d.Code)
	b.WriteString(": ")
	b.WriteString(d.text())
	return b.String()
}

// text is what String writes after the code: the message, the frames and the fix.
func (d Diagnostic) text() string {
	var b strings.Builder
	b.WriteString(d.Message)
	if len(d.Frames) > 0 {
		b.WriteString(" [frames ")
		b.WriteString(FormatRanges(d.Frames))
		b.WriteByte(']')
	}
	if d.Fix != "" {
		b.WriteString("; fix: ")
		b.WriteString(d.Fix)
	}
	return b.String()
}

// Sort orders ds by file, line, column, code and object, then by the remaining fields, so the same findings always come out in the same order.
func Sort(ds []Diagnostic) {
	slices.SortStableFunc(ds, compare)
}

func compare(a, b Diagnostic) int {
	return cmp.Or(
		cmp.Compare(a.File, b.File),
		cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.Column, b.Column),
		cmp.Compare(a.Code, b.Code),
		cmp.Compare(a.Object, b.Object),
		cmp.Compare(severityRank(a.Severity), severityRank(b.Severity)),
		cmp.Compare(a.Stage, b.Stage),
		cmp.Compare(a.Field, b.Field),
		slices.CompareFunc(a.Frames, b.Frames, func(x, y [2]int) int {
			return cmp.Or(cmp.Compare(x[0], y[0]), cmp.Compare(x[1], y[1]))
		}),
		cmp.Compare(a.Message, b.Message),
		cmp.Compare(a.Fix, b.Fix),
	)
}

// severityRank puts errors before warnings before infos when everything else ties.
func severityRank(s string) int {
	switch s {
	case Error:
		return 0
	case Warning:
		return 1
	case Info:
		return 2
	}
	return 3
}

// HasErrors reports whether any diagnostic in ds has error severity.
func HasErrors(ds []Diagnostic) bool {
	return slices.ContainsFunc(ds, func(d Diagnostic) bool { return d.Severity == Error })
}

// Ranges merges frame numbers into sorted inclusive ranges: 1,2,3,7,9,10 gives [1,3] [7,7] [9,10]. Duplicates are merged; frames is not modified.
func Ranges(frames []int) [][2]int {
	if len(frames) == 0 {
		return nil
	}
	fs := slices.Clone(frames)
	slices.Sort(fs)
	fs = slices.Compact(fs)
	out := [][2]int{{fs[0], fs[0]}}
	for _, f := range fs[1:] {
		last := &out[len(out)-1]
		if f == last[1]+1 {
			last[1] = f
			continue
		}
		out = append(out, [2]int{f, f})
	}
	return out
}

// FormatRanges writes ranges as text: [1,3] [7,7] gives "1-3,7".
func FormatRanges(ranges [][2]int) string {
	var b strings.Builder
	for i, r := range ranges {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(r[0]))
		if r[1] != r[0] {
			b.WriteByte('-')
			b.WriteString(strconv.Itoa(r[1]))
		}
	}
	return b.String()
}

// UsageError is a mistake in how a command was called, found by the code it calls: the command line exits 2 on it and shows the command's usage.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

// Usagef returns a UsageError with a formatted message.
func Usagef(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...)}
}

// FailedError is an error whose cause a stage reported as diagnostics: it reads as the first error among them with its fix, so a caller that passes on the error alone still says why, and the -json failure document of a command that returns it holds the diagnostics.
type FailedError struct {
	// Err is what failed, such as scenecore2.ErrNotBuilt, which errors.Is finds.
	Err         error
	Diagnostics []Diagnostic
}

// Failed returns err with the diagnostics that say why: a FailedError, or err itself when none of them is an error.
func Failed(err error, ds []Diagnostic) error {
	if !HasErrors(ds) {
		return err
	}
	return &FailedError{Err: err, Diagnostics: ds}
}

func (e *FailedError) Error() string {
	d := e.Diagnostics[slices.IndexFunc(e.Diagnostics, func(d Diagnostic) bool { return d.Severity == Error })]
	msg := d.Message
	if d.Line > 0 {
		msg = "line " + strconv.Itoa(d.Line) + ": " + msg
	}
	if d.Fix != "" {
		msg += "; fix: " + d.Fix
	}
	return msg
}

func (e *FailedError) Unwrap() error { return e.Err }

// ErrNotGLB is the error of a command that reads the chunks of a .glb itself and was given a file that holds none.
var ErrNotGLB = errors.New("not a binary glTF (.glb) file; fix: re-export or re-download the model as binary glTF (.glb)")
