// Package cli implements the kiln command line: a table of subcommands, each with its own flag set, writing to the streams of an app so tests can capture them.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/gen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Exit codes Run returns.
const (
	ExitOK      = 0 // success, or help that was asked for
	ExitFailed  = 1 // the command failed or reported an error-severity diagnostic
	ExitUsage   = 2 // the command was called wrongly
	jsonVersion = 1 // version of every JSON document kiln writes to stdout
)

// app is what the subcommands read from and write to, and the parts a test replaces.
type app struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	// lookPath finds an external program such as ffmpeg; nil means exec.LookPath.
	lookPath func(file string) (string, error)
	// probeBakeOpts optionally overrides scene.ProbeBakeOptions in tests (e.g. cache dir and bake counters).
	probeBakeOpts *scene.ProbeBakeOptions
	// executable returns the running kiln's path, next to which kiln preview looks for kiln-preview; nil means os.Executable.
	executable func() (string, error)
	// previewDir is the preview endpoint directory; empty means previewipc.DefaultDir.
	previewDir string
	// assetsClient reaches the asset libraries; nil means assets.NewClient, and tests point it at recorded responses.
	assetsClient *assets.Client
	// assetsCreds finds and stores asset source keys; nil means assets.DefaultCredentials.
	assetsCreds *assets.Credentials
	// assetsTerm is the terminal kiln assets prompts through; nil means the real one.
	assetsTerm *assetsTerm
	// clock is the time kiln assets get and kiln gen record; nil means time.Now.
	clock func() time.Time
	// genClient reaches the generative providers; nil means gen.NewClient, and tests point it at fakes.
	genClient *gen.Client
	// genCache holds paid results; nil means gen.DefaultCache.
	genCache *gen.Cache
	// genUpload runs the KILN_GEN_UPLOAD_CMD command line; nil runs it through the shell.
	genUpload func(ctx context.Context, line string) ([]byte, error)
}

// command is one subcommand of kiln.
type command struct {
	// name is the word after kiln that runs it.
	name string
	// args is what follows [flags] in its usage line, if anything.
	args string
	// summary is the one line kiln help shows for it.
	summary string
	// define adds the command's flags to fs and returns what runs once they are parsed; args are the positional arguments, which may come before, between or after the flags.
	define func(a *app, fs *flag.FlagSet) func(args []string) error
	// noStep is why kiln pipeline cannot run the command as a step, such as a server that never returns; empty when it can, in its own process or, outside the pipeline's directory, as a kiln process started there.
	noStep string
}

// commands are kiln's subcommands in the order kiln help lists them, help itself last. A command joins the table only once it is implemented.
var commands = []*command{initCommand, scoreCommand, renderCommand, framesCommand, viewsCommand, turntableCommand, showcaseCommand, camtrackCommand, spriteCommand, iconCommand, skyCommand, moodCommand, iblCommand, probesCommand, materialCommand, matopsCommand, partsCommand, atlasCommand, textureCommand, texpackCommand, batchCommand, pipelineCommand, bakeCommand, bakemapsCommand, cageCommand, vatCommand, projectCommand, assetsCommand, genCommand, tripoCommand, characterCommand, importCommand, convertCommand, meshCommand, remeshCommand, sdfbakeCommand, optimizeCommand, lodgenCommand, partitionCommand, collisionCommand, navmeshCommand, navcollideCommand, vehiclerigCommand, stackCommand, pivotCommand, transferCommand, vcolorCommand, csgCommand, fractureCommand, sculptCommand, shapeCommand, morphCommand, cadCommand, assembleCommand, kitbashCommand, scatterCommand, settleCommand, curveCommand, skinmeshCommand, haircardCommand, terrainCommand, splatCommand, roadCommand, waterCommand, treeCommand, grassCommand, rockCommand, archCommand, buildingCommand, dungeonCommand, bridgeCommand, propCommand, weaponCommand, vehicleCommand, decalCommand, decalgenCommand, vfxCommand, flipbookCommand, cardfitCommand, noiseCommand, drawCommand, exportCommand, retargetCommand, clipCommand, clothSeparateCommand, clothsimCommand, rigCommand, poseCommand, vrmCommand, ugcCommand, viewmodelCommand, uvCommand, trimCommand, scopesCommand, diffCommand, referenceCommand, compareCommand, fitCommand, inspectCommand, checkCommand, preflightCommand, budgetfitCommand, previewCommand, mcpCommand, schemaCommand, specCommand, billboardCommand, fenceCommand, seamCommand, caveCommand, socketCommand, instancerCommand, foliageCommand, hitboxCommand, cableCommand, biomeCommand, minimapCommand, trimpackCommand, stairsCommand, armorCommand, splineCommand, destructCommand, crowdCommand, lightbakeCommand, portalCommand, occluderCommand, waterbodyCommand, clothbakeCommand, clothmaskCommand, signCommand, emitterCommand, retargetmapCommand, meshdiffCommand, lightingCommand, furnitureCommand, modularCommand, skinbindCommand, shaderCommand, terraintileCommand, vfxtrailCommand, trackCommand, pickupCommand, proxyCommand, skyboxCommand, animgraphCommand, decalstampCommand, texbakeCommand, lensCommand, patrolCommand, bushCommand, turretCommand, lodpackCommand, ruinsCommand, cameraCommand, creatureCommand, texauditCommand, texsettingsCommand, surfacetypeCommand, campCommand, lipCommand, navlinkCommand, causticCommand, trapCommand, weatherCommand, deformCommand, mirrorCommand, dockCommand, trainCommand, shrineCommand, streetCommand, arrayCommand, texatlasCommand, texarrayCommand, cloudCommand, bevelCommand, subdivCommand, fortressCommand, spaceCommand, animbakeCommand, booleanCommand, matlibCommand, rigikCommand, glboptCommand, lowpolyCommand, voxelizeCommand, udimCommand, arenaCommand, ecosystemCommand, shrinkwrapCommand, wireCommand, texfilterCommand, pathplaceCommand, daylightCommand, rootmotionCommand, scaffoldCommand, islandCommand, stallCommand, graveyardCommand, mineCommand, shipCommand, sewerCommand, mechCommand, springCommand, perfCommand, tavernCommand, crystalCommand, siegeCommand, cyberCommand, rigcheckCommand, templeCommand, texelCommand, meshcleanCommand, solidifyCommand, smoothCommand, displaceCommand, farmCommand, vcolCommand, labCommand, lootCommand, planarCommand, uvcheckerCommand, screwCommand, normalxferCommand, mergeCommand, desertCommand, arcticCommand, matswapCommand, swampCommand, splitCommand, animclipCommand, lightmapuvCommand, volcanoCommand, wnormalsCommand, castCommand, coralCommand, waveCommand, triplanarCommand, texresizeCommand, animmergeCommand, arcadeCommand, extrudeCommand, edgesplitCommand, dojoCommand, starshipCommand, bendCommand, animmirrorCommand, blendshapeCommand, uvfixCommand, swatchCommand, morphanimCommand, texblurCommand, posebakeCommand, texdiffCommand, textransformCommand, islandsCommand, planetariumCommand, glbbudgetCommand, outpostCommand, outline3dCommand, texcomicCommand, bookstoreCommand, animpropCommand, shipyardCommand, colosseumCommand, datacenterCommand, texpatternCommand, texweatherCommand, explodeCommand, policeCommand, worksiteCommand, normdetailCommand, animconcatCommand, vikingCommand, skateparkCommand, texvoronoiCommand, submarineCommand, texwaveCommand, magicshopCommand, rangerCommand, observatoryCommand, shogunCommand, courtroomCommand, vtxcolorCommand, animtrimCommand, texmagicCommand, texbrickCommand, texgradientCommand, sanctuaryCommand, animscaleCommand, trainstationCommand, meshcutCommand, lighthouseCommand, texaoCommand, meshpivotCommand, pharmacyCommand, animrenameCommand, cyberbarCommand, hangarCommand, texcheckerCommand, texroughCommand, spaceportCommand, texmetallicCommand, animreverseCommand, meshflipCommand, catacombCommand, foundryCommand, botanicalCommand, texcurvCommand, breweryCommand, texflowCommand, meshscaleCommand, animoffsetCommand, postofficeCommand, excavationCommand, laundromatCommand, texsdfCommand, meshrotCommand, vineyardCommand, animdecimateCommand, barbershopCommand, teahouseCommand, broadcastCommand, texsparkCommand, texchromaCommand, texembossCommand, animposeCommand, bankCommand, watchmakerCommand, quarryCommand, printshopCommand, texdelightCommand, glassworksCommand, texsharpenCommand, auctionCommand, chaletCommand, meshtangentsCommand, floristryCommand, texbilateralCommand, texinvertCommand, potteryCommand, boxingCommand, meshboundsCommand, recordshopCommand, animfilterCommand, tailorCommand, newsstandCommand, vetclinicCommand, texvignetteCommand, texwrapCommand, carpenterCommand, animstatCommand, jazzclubCommand, texposterCommand, texcropCommand, newsroomCommand, animcopyCommand, boathouseCommand, toyshopCommand, clocktowerCommand, meshalignCommand, texsplatCommand, patisserieCommand, dentistCommand, texgridCommand, caravanCommand, animsmoothCommand, texhalftoneCommand, watermillCommand, sushiCommand, texbloomCommand, tollboothCommand, armoryCommand, butcherCommand, animsnapCommand, meshjitterCommand, texglitchCommand, texpixelateCommand, texcausticCommand, texwoodCommand, texfabricCommand, texmarbleCommand, oilrigCommand, distilleryCommand, helipadCommand, tanneryCommand, meshinflateCommand, apiaryCommand, solarfarmCommand, windfarmCommand, dyehouseCommand, meshtaperCommand, meshtwistCommand, texcloudsCommand, texditherCommand, texedgeCommand, texradialCommand, meshbendCommand, animstaggerCommand, meshshearCommand, lumberyardCommand, meshspherizeCommand, meshwaveCommand, texmosaicCommand, texmetalCommand, meshcenterCommand, texswirlCommand, texthresholdCommand, texlevelsCommand, texrustCommand, texstripesCommand, animextractCommand, texcurvesCommand, animshiftCommand, texscratchesCommand, texscalesCommand, meshnormalizeCommand, texcamoCommand, meshflattenCommand, meshrelaxCommand, animclampCommand, texcircuitCommand, texdotsCommand, texknurlCommand, meshdisplaceCommand, meshmirrorCommand, meshsolidifyCommand, texiceCommand, texlavaCommand, texbarkCommand, mesharrayCommand, texcobbleCommand, texgrassCommand, meshwireframeCommand, texsandCommand, meshsubdivCommand, texconcreteCommand, texwaterCommand, texleatherCommand, texplasterCommand, meshextrudeCommand, texsnowCommand, textileCommand, texskyCommand, meshscrewCommand, meshlatticeCommand, texdecalCommand, meshvoxelCommand, texruneCommand, texfoliageCommand, texfireCommand, meshshrinkwrapCommand, texcarpetCommand, texlightningCommand, meshskirtCommand, texsmokeCommand, texstoneCommand, texslimeCommand, meshcapCommand, texroofCommand, texgemCommand, meshcreaseCommand, texpaperCommand, meshbevelCommand, texpanelCommand, texglassCommand, texskinCommand, texfurCommand, texneonCommand, texgoldCommand, meshweldCommand, texmudCommand, texnormalblendCommand, texormpackCommand, meshuvprojectCommand, animdedupCommand, meshuvtransformCommand, meshcolorbakeCommand, meshmatassignCommand, meshremeshCommand, meshdecimateCommand, meshcolliderCommand, texheight2normalCommand, texsliceCommand, texchannelCommand, texnormal2heightCommand, meshscatterCommand, texpadCommand, meshinfoCommand, texcurvatureCommand, meshbridgeCommand, texseamlessCommand, meshsliceCommand, texmipCommand, meshtangentCommand, meshlodCommand, meshmergeCommand, meshsplitCommand, texroughnessCommand, meshnormalCommand, texunpackCommand, texemissiveCommand, meshrepairCommand, meshuvcheckCommand, meshtransformCommand, texflowmapCommand, texquantizeCommand, textrimCommand, texflipCommand, texshadowCommand, texgrimeCommand, texwearCommand, texdetailCommand, texrotateCommand, texsplatmapCommand, texcolorgradeCommand, meshuvpackCommand, texmatcapCommand, meshoutlineCommand, meshcageCommand, animcropCommand, meshbillboardCommand, meshgroundCommand, animinfoCommand, texnormalfixCommand, meshlightmapCommand, texpremulCommand, meshquantizeCommand, meshshadowCommand, animloopfixCommand, texhaldCommand, texpaletteswapCommand, texcubemapCommand, meshstripCommand, tex9sliceCommand, texcontactsheetCommand, meshskincheckCommand, meshdecalCommand, texstatsCommand, meshnavmeshCommand, texheightblendCommand, animrootmotionCommand, texmedianCommand, texoutline2dCommand, texcrtCommand, texborderCommand, meshskinfixCommand, meshsymmetryCommand, meshoptimizeCommand, meshinstCommand, texspec2metalCommand, animquatfixCommand, texsrgbCommand, meshlodcheckCommand, texgradientmapCommand, meshvcolorCommand, texmetal2specCommand, texflipbookCommand, texmotionvecCommand, texgrayscaleCommand, texblur2dCommand, animspeedscaleCommand, texpixelscaleCommand, meshboundsfixCommand, animmirrorxCommand, texspritetintCommand, meshexplodeCommand, animdropCommand, meshgridCommand, texcolorizeCommand, meshsubmeshCommand, meshuvcopyCommand, texwarpCommand, meshuvtileCommand, meshdoubleCommand, texnormal2aoCommand, texcolorblindCommand, animresampleCommand, texworleyCommand, meshpipeCommand, meshwallCommand, meshstairsCommand, texchannelmixCommand, meshterrainCommand, texuvgridCommand, texperlinCommand, texlensflareCommand, meshroofCommand, meshrockCommand, meshfenceCommand, meshtreeCommand, meshpillarCommand, texnebulaCommand, texwaternormalCommand, texhexgridCommand, texcrosshairCommand, meshwindowCommand, meshcrateCommand, meshroadCommand, meshdoorCommand, texdamageCommand, meshlampCommand, meshswordCommand, meshsignCommand, meshshieldCommand, meshflagCommand, texminimapCommand, meshfootbridgeCommand, mesharchCommand, meshtentCommand, meshbenchCommand, texbrickwallCommand, texwoodplankCommand, meshbarrelCommand, meshwellCommand, meshchestCommand, meshcampfireCommand, meshcartCommand, texmetalplateCommand, texcobblestoneCommand, meshfountainCommand, meshtableCommand, meshanvilCommand, meshchairCommand, meshcauldronCommand, meshbookshelfCommand, texfoliagecardCommand, meshgraveCommand, meshstatueCommand, meshcrystalCommand, meshladderCommand, texroofingCommand, meshportalCommand, meshpotteryCommand, meshbarricadeCommand, meshbedCommand, meshgearCommand, meshchainCommand, texchainmailCommand, meshaltarCommand, meshbeaconCommand, meshdockCommand, meshboatCommand, meshtowerCommand, texstainedglassCommand, meshwindmillCommand, meshlanternCommand, meshballistaCommand, meshcannonCommand, meshcatapultCommand, meshaxeCommand, meshbowCommand, meshstaffCommand, meshhelmCommand, meshpotionCommand, meshtorchCommand, meshcontainerCommand, meshkeyCommand, meshbookCommand, meshscaffoldingCommand, meshchandelierCommand, meshcraneCommand, texcircuitryCommand, meshhydrantCommand, meshhammerCommand, texmarbletileCommand, meshspearCommand, meshvendingCommand, meshcoinCommand, mesharcadeCommand, texparquetCommand, meshgemCommand, meshtrashcanCommand, meshbunkerCommand, meshbusstopCommand, meshmailboxCommand, meshhourglassCommand, meshclockCommand, meshbellCommand, meshtelescopeCommand, meshscarecrowCommand, meshswingCommand, meshphoneboothCommand, meshglobeCommand, meshbeehiveCommand, texgravelCommand, meshdeskCommand, texmossCommand, meshcabinetCommand, meshsofaCommand, meshbirdhouseCommand, meshcurtainCommand, meshkitchenCommand, meshbathtubCommand, meshdoghouseCommand, meshfurnaceCommand, texdirtCommand, meshfireplaceCommand, texasphaltCommand, meshdroneCommand, meshturretCommand, meshsolarCommand, texterrazzoCommand, meshradarCommand, texwallpaperCommand, meshairshipCommand, texdenimCommand, meshrobotCommand, texceramicCommand, texknitCommand, meshhelicopterCommand, meshforgeCommand, meshsubmarineCommand, meshchariotCommand, meshshipCommand, meshantennaCommand, meshwaterwheelCommand, meshgazeboCommand, texhologramCommand, meshbarnCommand, meshgreenhouseCommand, meshcabinCommand, meshpyramidCommand, meshpagodaCommand, meshgatehouseCommand, texcarbonCommand, texsandstoneCommand, meshventCommand, meshbalconyCommand, texwarningCommand, meshstageCommand, meshtrackCommand, meshtunnelCommand, meshgeneratorCommand, texslateCommand, mesharenaCommand, meshkioskCommand, texmetalgridCommand, meshrocketCommand, meshcarCommand, meshplaneCommand, meshtruckCommand, meshtrainCommand, meshbusCommand, meshufoCommand, meshbikeCommand, meshcraterCommand, meshsatelliteCommand, meshvolcanoCommand, meshwaterfallCommand, meshcolumnsCommand, meshcastleCommand, meshlighthouseCommand, meshobeliskCommand, meshreactorCommand, meshcryopodCommand, texpebbleCommand, meshpierCommand, meshaqueductCommand, meshcanalCommand, meshstadiumCommand, meshtankCommand, meshdamCommand, meshcolosseumCommand, meshobservatoryCommand, meshhovercraftCommand, meshmechCommand, texthatchCommand, texstuccoCommand, meshviaductCommand, meshtrebuchetCommand, texbambooCommand, meshfortressCommand, texshingleCommand, meshcathedralCommand, meshfactoryCommand, meshshrineCommand, meshtempleCommand, meshhangarCommand, meshhelipadCommand, meshwarehouseCommand, meshrefineryCommand, meshpowerplantCommand, meshgraveyardCommand, meshspaceportCommand, meshdungeonCommand, meshmausoleumCommand, meshsewerCommand, meshcatwalkCommand, meshmonasteryCommand, meshmosqueCommand, meshairfieldCommand, meshcryptCommand, meshjettyCommand, meshlaunchsiteCommand, meshtavernCommand, meshferriswheelCommand, meshcinemaCommand, meshcircusCommand, meshlibraryCommand, meshbankCommand, meshfirestationCommand, meshbazaarCommand, meshprisonCommand, meshsmithCommand, meshhospitalCommand, meshmuseumCommand, meshbakeryCommand, meshcourthouseCommand, meshpostofficeCommand, meshtheaterCommand, meshinnCommand, meshapothecaryCommand, meshpolicestationCommand, meshcarnivalCommand, meshcarouselCommand, meshforkliftCommand, meshwatertowerCommand, meshexcavatorCommand, meshbulldozerCommand, meshrollercoasterCommand, meshoilrigCommand, meshpolicecarCommand, meshambulanceCommand, meshtaxiCommand, meshfiretruckCommand, meshharvesterCommand, meshtractorCommand, meshsnowplowCommand, meshgarbageCommand, meshminingrigCommand, meshdrillCommand, meshyachtCommand, meshwagonCommand, meshstagecoachCommand, meshquadbikeCommand, meshsnowmobileCommand, meshjetskiCommand, meshgondolaCommand, meshkayakCommand, meshsleighCommand, meshgliderCommand, meshzeppelinCommand, meshskateboardCommand, meshcanoeCommand, meshraftCommand, texboneCommand, meshblimpCommand, meshscooterCommand, meshsledCommand, texcoralCommand, meshcarriageCommand, texfeatherCommand, textartanCommand, texvelvetCommand, texlaceCommand, texfeltCommand, texsuedeCommand, texcorkCommand, texchevronCommand, texfoamCommand, texsatinCommand, texpaisleyCommand, texhoundstoothCommand, meshdrumkitCommand, meshguitarCommand, meshgramophoneCommand, meshserverrackCommand, meshjukeboxCommand, meshpianoCommand, meshmicroscopeCommand, meshcameraCommand, meshconsoleCommand, meshprojectorCommand, meshtelevisionCommand, meshchemistryCommand, meshradioCommand, meshorganCommand, meshsupercomputerCommand, meshsaxophoneCommand, meshharpCommand, meshtrumpetCommand, meshmainframeCommand, meshpinballCommand, meshpooltableCommand, meshslotmachineCommand, meshchessboardCommand, meshbowlingCommand, meshrouletteCommand, meshgymCommand, meshboxingCommand, meshbasketballCommand, meshviolinCommand, meshsoccerCommand, meshbaseballCommand, meshfootballCommand, meshhockeyCommand, meshgolfCommand, meshwrestlingCommand, meshtennisCommand, meshbarbellCommand, meshdartboardCommand, meshtreadmillCommand, meshfoosballCommand, meshpingpongCommand, meshskeeCommand, meshairhockeyCommand, meshtrampolineCommand, meshclimbingwallCommand, meshdivingboardCommand, meshscoreboardCommand, meshbleachersCommand, meshpodiumCommand, meshpunchingbagCommand, meshsnowboardCommand, meshsurfboardCommand, mesharcheryCommand, meshskiCommand, meshkatanaCommand, meshhalberdCommand, meshmaceCommand, meshcrossbowCommand, meshflailCommand, meshdaggerCommand, meshscytheCommand, meshwarhammerCommand, meshgreatswordCommand, meshflintlockCommand, meshrevolverCommand, meshrifleCommand, meshgrenadeCommand, meshtorpedoCommand, meshmineCommand, meshshotgunCommand, meshbombCommand, meshlootboxCommand, meshammoboxCommand, meshmedkitCommand, meshmissileCommand, meshbackpackCommand, meshgrappleCommand, meshhoverboardCommand, meshgasmaskCommand, meshjetpackCommand, meshorreryCommand, meshcompassCommand, meshwalkietalkieCommand, meshsextantCommand, meshastrolabeCommand, meshsundialCommand, meshperiscopeCommand, meshabacusCommand, meshworkbenchCommand, meshradiotowerCommand, meshnvgCommand, meshdrillpressCommand, meshsawmillCommand, meshconveyorCommand, meshlatheCommand, meshwelderCommand, meshsiloCommand, meshboilerCommand, meshcompressorCommand, meshliftCommand, meshvalveCommand, meshpressCommand, meshpumpCommand, meshfoundryCommand, meshkilnCommand, meshcrusherCommand, meshhopperCommand, texdiamondCommand, texhoneycombCommand, texcopperCommand, texwoodgrainCommand, texstonewallCommand, texleafCommand, texscifiCommand, texcarbonfiberCommand, meshbrazierCommand, meshcandelabraCommand, meshspellbookCommand, meshrunestoneCommand, meshtrafficlightCommand, meshcrystalballCommand, meshparkingmeterCommand, meshbollardCommand, meshweathervaneCommand, meshmonolithCommand, meshgargoyleCommand, meshcatacombsCommand, meshpilloryCommand, meshwindturbineCommand, meshguillotineCommand, meshstreetlampCommand, meshclocktowerCommand, meshwatchtowerCommand, meshwatermillCommand, meshbelltowerCommand, meshsubstationCommand, meshpowerlineCommand, meshstreetcarCommand, meshsolartowerCommand, meshsatellitedishCommand, meshanchorCommand, meshbuoyCommand, meshfountainplazaCommand, meshshipwheelCommand, meshtreasurepileCommand, meshthroneCommand, mesharmoryrackCommand, meshroyalbedCommand, meshbanquetCommand, meshdivingbellCommand, meshharborcraneCommand, meshspyglassCommand, meshliferingCommand, meshgunpowderCommand, meshcannonballCommand, meshbathyscapheCommand, meshwheelchairCommand, meshmriCommand, meshgurneyCommand, meshoperatingtableCommand, meshdistilleryCommand, meshespressoCommand, meshbeertapCommand, meshwinerackCommand, meshcentrifugeCommand, meshincubatorCommand, meshfumeCommand, meshxrayCommand, meshtoriiCommand, meshivstandCommand, meshgongCommand, meshtaikoCommand, meshkotatsuCommand, meshshojiCommand, meshlawnmowerCommand, meshgrillCommand, meshwheelbarrowCommand, meshpicnicCommand, meshhenhouseCommand, meshhaybaleCommand, meshpagodalanternCommand, meshbamboofenceCommand, meshsleepingbagCommand, meshatmCommand, meshshoppingcartCommand, meshcoolerCommand, meshturnstileCommand, meshcashregisterCommand, meshguardboothCommand, meshmetaldetectorCommand, meshpitstopCommand, meshdisplaycaseCommand, meshwashingmachineCommand, meshfridgeCommand, meshovenCommand, meshmannequinCommand, meshcheckoutCommand, meshclawmachineCommand, meshfoodtruckCommand, meshdinerboothCommand, meshphotoboothCommand, meshlockerCommand, meshgachaponCommand, meshpopcornCommand, meshhotdogcartCommand, meshwatercoolerCommand, meshcubicleCommand, meshwhiteboardCommand, meshsynthCommand, meshspeakerstackCommand, meshdjboothCommand, meshtypewriterCommand, meshmixingboardCommand, meshrecordplayerCommand, meshsewingmachineCommand, meshtapereelCommand, meshspotlightCommand, meshpotterywheelCommand, meshgrindstoneCommand, meshloomCommand, meshmicstandCommand, meshroverCommand, meshwarpcoreCommand, meshholotableCommand, meshteleporterCommand, meshairlockCommand, meshshieldgenCommand, meshmininglaserCommand, meshspacesuitCommand, meshlanderCommand, meshcommandchairCommand, meshmedpodCommand, meshturretgunCommand, meshspacepodCommand, meshcryotubeCommand, meshcockpitCommand, meshrailgunCommand, meshhangardoorCommand, meshdropcrateCommand, meshbiolabCommand, meshhydroponicsCommand, meshcommtowerCommand, meshreactorroomCommand, meshsolarpodCommand, meshpowercoreCommand, meshioncannonCommand, meshhologramCommand, meshforcefieldCommand, meshlasercannonCommand, meshplasmacellCommand, meshdatadiskCommand, meshdronepadCommand, meshstarfighterCommand, meshhovercarCommand, meshdropshipCommand, meshcyberbikeCommand, meshvrmachineCommand, meshcyberdeskCommand, meshneonpanelCommand, mesharcadecabCommand, meshexosuitCommand, meshgravitywellCommand, meshplasmagunCommand, meshsubmarinedockCommand, meshmechheadCommand, meshmechlegCommand, meshdragonstatueCommand, meshportalgateCommand, meshmagicmirrorCommand, meshwarbannerCommand, meshbatteringramCommand, meshalchemystandCommand, meshsiegetowerCommand, meshskullthroneCommand, meshrunealtarCommand, meshcrystallampCommand, meshgolempedestalCommand, meshportalringCommand, meshmanaforgeCommand, meshspellcircleCommand, meshwizarddeskCommand, meshtavernbarCommand, meshmimicchestCommand, meshpendulumtrapCommand, meshportcullisCommand, meshdrawbridgeCommand, mesharmorstandCommand, meshspikewallCommand, meshbeerbarrelCommand, meshdungeoncellCommand, meshdarttrapCommand, meshwaystoneCommand, meshstocksCommand, meshbonfireCommand, meshtrapdoorCommand, meshironmaidenCommand, meshbountyboardCommand, meshsmithyCommand, meshiglooCommand, meshyurtCommand, meshguildsignCommand, meshtikiCommand, meshtotemCommand, meshwellheadCommand, meshbilliardCommand, meshkennelCommand, meshdiceCommand, meshnoticeboardCommand, texscaleCommand, meshsunclockCommand, meshfirepitCommand, meshcampstoveCommand, meshguardtowerCommand, meshwaterfountainCommand, texdamascusCommand, meshlanternpostCommand, texbraidCommand, texcorrugatedCommand, meshhammockCommand, meshmaildropCommand, meshoutpostCommand, meshsentryboxCommand, meshropebridgeCommand, meshwatchpostCommand, meshpergolaCommand, meshbirdbathCommand, meshruinedwallCommand, meshruinedpillarCommand, meshcairnCommand, meshdolmenCommand, meshstonearchCommand, meshcryptgateCommand, meshcathedralarchCommand, meshstonehengeCommand, mesharchbridgeCommand, meshweatherstationCommand, meshbeehiveboxCommand, meshtrellisCommand, meshmenhirCommand, meshraisedbedCommand, meshboathouseCommand, meshcrabtrapCommand, meshfishrackCommand, meshfloatingdockCommand, meshboattrailerCommand, meshseawallCommand, meshdrydockCommand, meshbuoybellCommand, meshfishingpierCommand, meshlightshipCommand, meshdockcraneCommand, meshpiergateCommand, meshcomposterCommand, meshlighthousebeaconCommand, meshnetshedCommand, meshairshipdockCommand, meshsteamengineCommand, meshclockworkgearCommand, meshbrasspipeCommand, meshphonographCommand, meshgrainmillCommand, meshbutterchurnCommand, meshcheesepressCommand, meshwinepressCommand, meshstableCommand, meshhitchingpostCommand, meshciderpressCommand, meshdovecoteCommand, meshrootcellarCommand, meshroastspitCommand, meshgranaryCommand, meshsmokehouseCommand, meshhearthCommand, meshiceboxCommand, meshhorsewagonCommand, meshwoodstoveCommand, meshraingaugeCommand, meshlevelcrossingCommand, meshcorralCommand, meshsewingloomCommand, meshrailswitchCommand, meshtrainbufferCommand, meshwatercraneCommand, meshnewsstandCommand, meshcoaltowerCommand, meshsubwaygateCommand, meshsignalsboxCommand, meshticketmachineCommand, meshfruitstandCommand, meshflowerstallCommand, meshicecreamcartCommand, meshstreetvendorCommand, meshticketboothCommand, meshfortuneboxCommand, meshstrengthtesterCommand, meshbumpercarCommand, meshcircustentCommand, meshbandstandCommand, meshshootinggalleryCommand, meshdunktankCommand, meshcottoncandyCommand, meshpuppetstageCommand, meshtheaterseatCommand, meshclapperboardCommand, meshstagecurtainCommand, meshballooncartCommand, meshboommicCommand, meshroundhouseCommand, meshplatformbenchCommand, mesholivepressCommand, meshpaddockCommand, texrattanCommand, meshglassblowerCommand, meshgrandfatherclockCommand, meshpotterykilnCommand, meshbirdcageCommand, meshgreenhousebenchCommand, meshsunbedCommand, meshseedcabinetCommand, meshdisplayrackCommand, meshbeekeepingCommand, meshboilermachineCommand, meshforgehearthCommand, meshpipeorganCommand, meshprintingpressCommand, meshharpsichordCommand, texherringboneCommand, meshbowlinglaneCommand, meshbasketballhoopCommand, texquiltCommand, meshbookbinderyCommand, texsequinCommand, meshboxingringCommand, meshskateparkCommand, texknurlingCommand, texmacrameCommand, texcircuitboardCommand, texcheckplateCommand, meshlifeguardchairCommand, texterracottaCommand, meshsurfboardrackCommand, meshweightbenchCommand, texwroughtironCommand, meshkayakrackCommand, meshgolfcartCommand, meshclimbingframeCommand, meshslidesetCommand, meshswingframeCommand, texshojiCommand, meshhotairballoonCommand, texazulejoCommand, meshclockworkorreryCommand, meshobservatorydomeCommand, texsandduneCommand, texglacierCommand, meshseismographCommand, meshmerrygoroundCommand, meshfishingboatCommand, meshseesawCommand, meshcatamaranCommand, meshcampchairCommand, meshplanetariumCommand, meshsandboxCommand, meshhydroplaneCommand, meshsubmersibleCommand, texburlapCommand, meshbiplaneCommand, meshairboatCommand, meshspeedboatCommand, meshlifeboatCommand, texlouverCommand, texlinenCommand, meshzeppelinhangarCommand, meshdumptruckCommand, texpegboardCommand, meshcementmixerCommand, texfleeceCommand, texacousticCommand, meshcranetruckCommand, textatamiCommand, meshroadrollerCommand, meshcombineCommand, texrubbermatCommand, texcanvasCommand, meshplowCommand, meshschoolbusCommand, texbasaltCommand, texcorkboardCommand, meshcitybusCommand, meshgarbagetruckCommand, textravertineCommand, meshtowtruckCommand, texgraniteCommand, meshicecreamtruckCommand, meshmailtruckCommand, meshdeliveryvanCommand, meshfireengineCommand, texobsidianCommand, meshboxtruckCommand, texlimestoneCommand, meshambulancevanCommand, meshsubwaytrainCommand, meshzamboniCommand, meshsnowcatCommand, meshcablecarCommand, meshreachstackerCommand, meshmonorailCommand, meshchairliftCommand, meshgondolaliftCommand, meshtramcarCommand, meshpirateshipCommand, meshvikingboatCommand, meshtugboatCommand, meshferryboatCommand, meshcontainershipCommand, texpatinaCommand, meshsailboatCommand, texwetasphaltCommand, texmossyrockCommand, texsnowtrackCommand, texpinebarkCommand, texrustplateCommand, texwetcobbleCommand, texbirchCommand, meshgantrycraneCommand, meshartilleryCommand, meshhalftrackCommand, meshbackhoeCommand, texforestfloorCommand, texcrackedmudCommand, meshloggingtruckCommand, meshtanktruckCommand, meshradarvanCommand, meshstreetsweeperCommand, mesharmoredcarCommand, meshgraderCommand, texmuddygroundCommand, meshskidsteerCommand, meshcarcarrierCommand, meshmissiletruckCommand, meshflatbedtruckCommand, meshhumveeCommand, texbrushedsteelCommand, meshdronequadCommand, meshjeepCommand, meshbulldozertrackCommand, texcarbonweaveCommand, meshforklifttruckCommand, meshgyrocopterCommand, texchainlinkCommand, meshgliderplaneCommand, meshtractorfarmCommand, meshatvCommand, texgravelroadCommand, texdryearthCommand, texredclayCommand, texhexmeshCommand, texbarbedwireCommand, meshjetskiboatCommand, meshhovercraftboatCommand, texcobblewetCommand(), texslateroofCommand(), texterrazzotileCommand(), texmudcrackCommand, texsanddunesCommand, texicecrackCommand, meshcanoecraftCommand, meshkayakboatCommand, meshrowboatcraftCommand, texlavaflowCommand, meshsailboatcraftCommand, texmossrockCommand, meshicebreakerCommand, meshpontoonboatCommand, meshcargoshipCommand, texsnowdriftCommand, meshlongshipCommand, meshgalleonCommand, texparquetwoodCommand, texashgroundCommand, texcorrugatedrustCommand, texcinderblockCommand, textatamiweaveCommand, texleatherquiltCommand, texscalesarmorCommand, meshjunkshipCommand, texcanvasfabricCommand, texbamboomatCommand, meshtrawlerCommand, meshsteamshipCommand, meshgondolaboatCommand, meshdestroyerCommand, meshhouseboatCommand, meshcatapultsiegeCommand, meshdhowsailCommand, meshyachtboatCommand, meshcannonfieldCommand, meshtorchwallCommand, meshchandeliersCommand, meshbookcaseCommand, meshpotionrackCommand, meshanvilforgeCommand, meshalchemyvatCommand, texbarkpineCommand, meshmortarCommand, meshgrandfatherCommand, texbarkbirchCommand, texterracottaroofCommand, texstuccowallCommand, meshsarcophagusCommand, meshcoffinCommand, texgranitepolishCommand, meshtreasurechestCommand, texmarbleveinCommand, texbasaltcolumnCommand, meshsphinxCommand, meshzigguratCommand, meshpylonscifiCommand, meshradararrayCommand, meshcraneboomCommand, texcarpetpersianCommand, texcrystalveinCommand, texfabricvelvetCommand, meshobeliskruneCommand, meshorganpipeCommand, texhologridCommand, meshgrandpianoCommand, meshporticoCommand, texceramicmosaicCommand, texplastercrackCommand, meshbellstandCommand, texdenimtwillCommand, meshgargoyleperchCommand, texknitwoolCommand, meshpulpitCommand, textweedwoolCommand, texlinenweaveCommand, texpaperwallCommand, meshmahjongCommand, meshconfessionalCommand, meshpokertableCommand, texpaintchipCommand, texgoldleafCommand, texconcreteformCommand, texanodizedCommand, meshdrumwarCommand, texsilverplateCommand, texgraffitiwallCommand, meshaltarstoneCommand, meshgoatableCommand, meshdiningtableCommand, meshwarhornCommand, meshcrapsCommand, meshthronechairCommand, meshshogitableCommand, meshdaisCommand, meshoctagonringCommand, meshwrestlingringCommand, meshgoalpostCommand, meshhoopballCommand, texastroturfCommand, texcourtmapleCommand, meshskatebowlCommand, meshtennisnetCommand, texclaycourtCommand, loopcutCommand, latticeCommand, unsubdivCommand, quadifyCommand, fcurveCommand, driverCommand, dirtyvcCommand, oceanCommand, softbodyCommand, rigidbodyCommand, vweightCommand, bboneCommand, boidsCommand, quadremeshCommand, dynpaintCommand, text3dCommand, surfacedeformCommand, ikchainCommand, soundbakeCommand, buildmodCommand, laplacianCommand, meshdeformCommand, bvhCommand, correctiveCommand, splineikCommand, normaleditCommand, hookCommand, meshcacheCommand, ragdollCommand, liquidsimCommand, meshdugoutCommand, textrackrubberCommand, texpoolwaterCommand, meshskirackCommand, texfoammatCommand, meshbunkbedCommand, meshcanopybedCommand, texrubbergridCommand, texcheckerplateCommand, meshwardrobeCommand, texperforatedmetalCommand, texasphaltstripeCommand, texweldedseamCommand, meshkitchenislandCommand, meshvanityCommand, meshbarcounterCommand, meshchimneystackCommand, meshrockingchairCommand, texcastironCommand, texterracottatileCommand, meshshowerstallCommand, meshdiningchairCommand, texporcelainCommand, meshchaiseloungeCommand, mesharmchairCommand, texmosaicglassCommand, texcircuitgoldCommand, texsolarcellCommand, texceramicglazeCommand, meshweaponlockerCommand, texacoustictileCommand, texventlouverCommand, texkevlarweaveCommand, meshammocrateCommand, meshcryochamberCommand, meshmedcabinetCommand, meshconsoledeskCommand, meshradarconsoleCommand, meshtorpedorackCommand, meshsonarstationCommand, meshdeskofficeCommand, meshfilecabinetCommand, meshcoffeetableCommand, meshstasisvatCommand, meshprinterofficeCommand, texribbedrubberCommand, texacousticfoamCommand, meshserverbladeCommand, meshairlockdoorCommand, texchainlinkfenceCommand, texcarbonhoneycombCommand, meshgeneratorpodCommand, texbrushedtitaniumCommand, meshmissilepodCommand, meshflakcannonCommand, meshartillerygunCommand, meshbarricadewallCommand, meshfieldtentCommand, meshsnipernestCommand, meshcontrolpanelCommand, meshturbinejetCommand, texperforatedsteelCommand, meshsolararrayCommand, meshforkliftpropCommand, texquiltedleatherCommand, meshhoverbikeCommand, meshdrillrigCommand, matanimCommand, vbakeCommand, dqsCommand, meshtankturretCommand, animbreakdownCommand, texbamboofloorCommand, gridfillCommand, warpCommand, smokesimCommand, meshanalysisCommand, beautifyCommand, meshmechlegsCommand, realizeCommand, meshcargotruckCommand, meshbridgearchCommand, meshcargoplaneCommand, meshsilobunkerCommand, texvolcanicrockCommand, meshfueltankerCommand, meshcranetowerCommand, meshhelipadpropCommand, meshlaunchrampCommand, meshshipanchorCommand, meshbuoymarkerCommand, meshlighthousepropCommand, texslatecliffCommand, animpropagateCommand, maskextractCommand, meshteleporterpadCommand, texwovenrattanCommand, meshhologramtableCommand, meshreactorcoreCommand, texcopperpatinaCommand, texmossystoneCommand, texiceglacierCommand, meshgantrybridgeCommand, texhaircardCommand, meshpatrolboatCommand, meshsubmarinehullCommand, meshspaceprobeCommand, meshfuelpumpCommand, meshfirehydrantCommand, meshstreetbenchCommand, meshroadbarrierCommand, texcorrugatedtinCommand, texdamagedplasterCommand, meshtrafficconeCommand, meshcryopodrackCommand, mesharcadeboxCommand, meshvendingdrinkCommand, meshpayphoneboothCommand, texmarbleslabCommand, meshbillboardpropCommand, meshbusstoppropCommand, meshdumpsterbinCommand, meshairconditionerCommand, meshsecuritycamCommand, meshlaserturretCommand, meshmedbaybedCommand, meshfuseboxwallCommand, meshlabcentrifugeCommand, meshradiodishCommand, meshpostboxpropCommand, meshsupplydropCommand, meshwaterheaterCommand, meshmanholecoverCommand, meshsolarheaterCommand, texleatherstitchCommand, meshatmkioskCommand, texcobblestreetCommand, meshticketgateCommand, meshxrayscannerCommand, texhexpaverCommand, texbrassplateCommand, texstainedwoodCommand, texdenimfabricCommand, texagedconcreteCommand, meshpalletjackCommand, meshshopcartCommand, meshhandtruckCommand, meshcabletrayCommand, meshventductCommand, meshexitsignCommand, meshbaggagebeltCommand, meshfirealarmCommand, meshsprinklerheadCommand, meshluggagecartCommand, meshhospitalcartCommand, meshrobotarmCommand, meshaircompressorCommand, meshcnclatheCommand, texslatefloorCommand, texceramicgridCommand, meshweldingcartCommand, texwovenburlapCommand, meshbandsawCommand, texcrackedasphaltCommand, texrustysteelCommand, meshgaragedoorCommand, meshguardshackCommand, meshmillmachineCommand, meshcarwashCommand, meshpressbrakeCommand, meshtollboothCommand, meshgasstationCommand, meshconveyorsortCommand, meshloadingdockCommand, meshcheckpointCommand, meshwarehousebayCommand, texbrickherringboneCommand, texwoodshinglesCommand, meshoilpumpjackCommand, meshbridgecraneCommand, meshpinballpropCommand, meshjukeboxpropCommand, texmossybarkCommand, meshblacksmithforgeCommand, texsandstonewallCommand, texwetconcreteCommand, meshspinningwheelCommand, meshstasisCommand, meshmechbayCommand, meshchuckwagonCommand, enginenamesCommand, namelintCommand, maskCommand, hidemaskCommand, knifeCommand, texlayerCommand, helperboneCommand, simbonesCommand, hlodCommand, tilesetCommand, skillCommand}

// helpSummary is the help subcommand's line in the listing.
const helpSummary = "Show the commands, or one command's flags"

// usageError is a mistake in how a command was called: it exits 2 and shows the command's usage.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

// usagef returns a usageError with a formatted message.
func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

// errReported is returned by a command that already wrote why it failed (its diagnostics, or a JSON document with ok false): Run exits 1 without adding a message.
var errReported = errors.New("failure already reported")

// Run runs kiln with args, the arguments after the program name, and returns the exit code: ExitOK on success or help, ExitFailed when a command fails, ExitUsage when it is called wrongly.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return run(args, &app{stdin: stdin, stdout: stdout, stderr: stderr})
}

func run(args []string, a *app) int {
	if len(args) == 0 {
		printUsage(a.stderr)
		return ExitUsage
	}
	name, rest := args[0], args[1:]
	switch name {
	case "help", "-h", "-help", "--help":
		return help(rest, a)
	}
	c := lookup(name)
	if c == nil {
		fmt.Fprintf(a.stderr, "kiln: unknown command %q\nRun 'kiln help' for the commands.\n", name)
		return ExitUsage
	}
	out := &countingWriter{w: a.stdout}
	ca := *a
	ca.stdout = out
	fs := newFlagSet(c, a.stderr)
	exec := c.define(&ca, fs)
	// The flag package calls Usage on every parse error; the full flag list is kept for -h, and a mistake gets only a pointer to it.
	fullUsage := fs.Usage
	fs.Usage = func() {}
	positional, err := parseInterspersed(fs, rest)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fullUsage()
			return ExitOK
		}
		failJSON(c, fs, rest, false, out, err)
		shortUsage(c, fs, rest, false, err, a.stderr)
		return ExitUsage
	}
	if err := exec(positional); err != nil {
		if errors.Is(err, errReported) {
			failJSON(c, fs, rest, true, out, err)
			return ExitFailed
		}
		fmt.Fprintf(a.stderr, "kiln %s: %v\n", c.name, err)
		failJSON(c, fs, rest, true, out, err)
		if _, ok := errors.AsType[*usageError](err); ok {
			shortUsage(c, fs, rest, true, err, a.stderr)
			return ExitUsage
		}
		return ExitFailed
	}
	return ExitOK
}

// shortUsage follows a usage error on stderr: the usage line, the description of the flag the error names, if any, and where the full flag list is. With -json the error is already in the JSON document and on the line before, so nothing is added: the full list would cost a calling agent kilobytes of context on every mistake.
func shortUsage(c *command, fs *flag.FlagSet, rest []string, parsed bool, err error, w io.Writer) {
	if jsonRequested(fs, rest, parsed) {
		return
	}
	fmt.Fprintf(w, "usage: %s\n", c.usage(fs))
	if f := fs.Lookup(flagNamed(err.Error())); f != nil {
		name, usage := flag.UnquoteUsage(f)
		fmt.Fprintf(w, "  -%s %s\n    \t%s\n", f.Name, name, usage)
	}
	fmt.Fprintf(w, "Run 'kiln help %s' for all its flags.\n", c.name)
}

// flagNamed returns the name of the flag an error message from the flag package is about, such as size in `invalid value "big" for flag -size: ...`, or "" when it names none.
func flagNamed(msg string) string {
	for _, marker := range []string{" for flag -", " for -", "flag needs an argument: -"} {
		if _, after, ok := strings.Cut(msg, marker); ok {
			name, _, _ := strings.Cut(after, ":")
			return name
		}
	}
	return ""
}

// errSeeStderr is the error of the -json failure envelope of a command that reported why it failed on stderr only.
const errSeeStderr = "the command failed; see stderr"

// failJSON keeps the -json promise that stdout carries exactly one JSON document, also on failure: when the command has a -json flag that was asked for and the command wrote nothing to stdout, it writes a failure envelope there.
func failJSON(c *command, fs *flag.FlagSet, rest []string, parsed bool, out *countingWriter, err error) {
	if out.n > 0 || !jsonRequested(fs, rest, parsed) {
		return
	}
	msg := err.Error()
	if errors.Is(err, errReported) {
		msg = errSeeStderr
	}
	_ = writeJSON(out, result{Version: jsonVersion, Command: c.name, OK: false, Error: msg, Diagnostics: []diag.Diagnostic{}})
}

// jsonRequested reports whether -json is on: from the parsed flag when parsing succeeded, otherwise by looking for it in the raw arguments, since a failed parse leaves later flags unset.
func jsonRequested(fs *flag.FlagSet, rest []string, parsed bool) bool {
	f := fs.Lookup("json")
	if f == nil {
		return false
	}
	if parsed {
		on, _ := strconv.ParseBool(f.Value.String())
		return on
	}
	on := false
	for _, arg := range rest {
		if arg == "--" {
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if !strings.HasPrefix(arg, "-") || name != "json" {
			continue
		}
		if !hasValue {
			on = true
			continue
		}
		if v, err := strconv.ParseBool(value); err == nil {
			on = v
		}
	}
	return on
}

// result is the smallest JSON document a command writes with -json: every document kiln writes starts with these fields.
type result struct {
	Version int    `json:"version"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	// BuildCache says whether the .glb of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml argument came from the build cache: hit, miss or off. It is absent when the command built no model.
	BuildCache  buildCacheUse     `json:"buildCache,omitempty"`
	Diagnostics []diag.Diagnostic `json:"diagnostics"`
}

// writeJSON writes v to w as one JSON document indented by two spaces with a trailing newline, without HTML escaping.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// countingWriter counts the bytes a command writes to stdout, so Run knows whether a JSON document is already there.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// parseInterspersed parses args with fs, allowing flags after positional arguments (kiln check scene.yaml -json), and returns the positional arguments in order. A "--" ends the flags: everything after it is positional.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		consumed := len(args) - fs.NArg()
		rest := fs.Args()
		if consumed > 0 && args[consumed-1] == "--" {
			// The flag package stops at "--" and drops it; a flag whose value is "--" would also end here, which kiln's flags never need.
			return append(positional, rest...), nil
		}
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// help runs kiln help: the listing with no arguments, else the usage of the one command named.
func help(args []string, a *app) int {
	switch len(args) {
	case 0:
		printUsage(a.stdout)
		return ExitOK
	case 1:
		if args[0] == "help" {
			fmt.Fprintf(a.stdout, "usage: kiln help [command]\n\n%s.\n", helpSummary)
			return ExitOK
		}
		c := lookup(args[0])
		if c == nil {
			fmt.Fprintf(a.stderr, "kiln help: unknown command %q\nRun 'kiln help' for the commands.\n", args[0])
			return ExitUsage
		}
		fs := newFlagSet(c, a.stdout)
		c.define(a, fs)
		fs.Usage()
		return ExitOK
	default:
		fmt.Fprintln(a.stderr, "usage: kiln help [command]")
		return ExitUsage
	}
}

// lookup returns the command called name, or nil.
func lookup(name string) *command {
	for _, c := range commands {
		if c.name == name {
			return c
		}
	}
	return nil
}

// printUsage writes kiln's usage and the list of its commands to w.
func printUsage(w io.Writer) {
	fmt.Fprint(w, "usage: kiln <command> [flags] [arguments]\n\nCommands:\n")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, c := range commands {
		fmt.Fprintf(tw, "  %s\t%s\n", c.name, c.summary)
	}
	fmt.Fprintf(tw, "  help\t%s\n", helpSummary)
	_ = tw.Flush()
	fmt.Fprint(w, "\nRun 'kiln help <command>' for a command's flags.\n")
}

// newFlagSet returns the flag set for c, writing errors and usage to w: every command's usage is its usage line, its summary and its flags.
func newFlagSet(c *command, w io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("kiln "+c.name, flag.ContinueOnError)
	fs.SetOutput(w)
	fs.Usage = func() {
		fmt.Fprintf(w, "usage: %s\n\n%s.\n", c.usage(fs), c.summary)
		hasFlags := false
		fs.VisitAll(func(*flag.Flag) { hasFlags = true })
		if hasFlags {
			fmt.Fprint(w, "\nFlags:\n")
			fs.PrintDefaults()
		}
	}
	return fs
}

// usage returns how c is called, its usage line without the "usage: " in front; fs holds the command's flags.
func (c *command) usage(fs *flag.FlagSet) string {
	line := "kiln " + c.name
	hasFlags := false
	fs.VisitAll(func(*flag.Flag) { hasFlags = true })
	if hasFlags {
		line += " [flags]"
	}
	if c.args != "" {
		line += " " + c.args
	}
	return line
}

// Shared flags.

// Limits of the shared flags.
const (
	maxEdge = 8192 // largest -size width or height
	maxSS   = 3    // largest -ss factor
)

const assetRootUsage = "resolve 3D scene assets from project `directory` (defaults to the scene directory)"

// common holds the flags shared by render, frames, views, inspect and check.
type common struct {
	assetRoot        string
	size             size
	ss               int
	msaa             int
	fxaa             string
	fxaaMode         render.FXAAMode
	fogShadowSamples int
	shadow           int
	anim             string
	fps              int
	loop             bool
	camera           string
	json             bool
	// device is -device as given; pinned is the device the run's first session chose (see pinDevice).
	device     string
	pinned     *render.DeviceInfo
	pathDevice *gpu.HardwareRenderer

	// renders is whether rendering flags (-ss, -msaa, -fxaa, -fog-shadow-samples) are defined.
	renders bool
	// pose is whether -t and -frame are defined (render and inspect).
	pose  bool
	t     float64
	frame int
	tSet  bool // -t was given
	// vars are -param, of render and views, and the model seed render's -seed also sets.
	vars modelVars
}

// addCommon adds the shared flags to fs. With renders it adds -ss, -msaa, -fxaa and -fog-shadow-samples and describes -size as the output size; without it (check, which never renders) -size is only the viewport the framing checks measure against. With pose it also adds -t and -frame, which pick the pose time for render and inspect. None of them is named h, so -h always shows help.
func addCommon(fs *flag.FlagSet, pose, renders bool) *common {
	c := &common{size: size{W: 960, H: 540}, ss: 1, fxaa: "auto", fogShadowSamples: 4, pose: pose, renders: renders}
	fs.StringVar(&c.assetRoot, "asset-root", "", assetRootUsage)
	if renders {
		fs.Var(&c.size, "size", "output size `WxH`. On -device cpu, NSGo's software GPU uses every core and a frame costs as much for its triangles as for its pixels: 16,000 triangles at 480x270 take a few seconds, 540,000 about a minute")
		fs.IntVar(&c.ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d): render at W*N x H*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu", maxSS))
		fs.IntVar(&c.msaa, "msaa", 0, "multisample count `N`, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1")
		fs.StringVar(&c.fxaa, "fxaa", "auto", "FXAA post-process `mode` (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss")
		fs.IntVar(&c.fogShadowSamples, "fog-shadow-samples", 4, fmt.Sprintf("directional shadow samples `N` per local fog volume ray (0-%d, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light", render3d.MaxFogVolumeShadowSamples))
		addDeviceFlag(fs, &c.device)
	} else {
		fs.Var(&c.size, "size", "viewport `WxH` the framing checks measure against, such as the size you will render at; nothing is rendered")
	}
	fs.IntVar(&c.shadow, "shadow-res", 0, "width and height in `texels` of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it")
	fs.StringVar(&c.anim, "anim", "", "timeline cutscene `file` (*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument")
	fs.IntVar(&c.fps, "fps", anim.DefaultFPS, fmt.Sprintf("frames per second `N` of -anim, 1-%d: the clip has round(length*N) frames, and frame n is posed at t=(n-1)/N", anim.MaxFPS))
	fs.BoolVar(&c.loop, "loop", false, "-anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames")
	fs.StringVar(&c.camera, "camera", "", "render through the camera with this `id` instead of the scene's current camera: a camera object, or a glTF camera node of a model as <object>/<node name> or <object>/#<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts")
	fs.BoolVar(&c.json, "json", false, "write one JSON document to stdout, also on failure")
	if pose {
		fs.Float64Var(&c.t, "t", 0, "pose time in `seconds`, from 0 to the length of -anim; excludes -frame")
		fs.IntVar(&c.frame, "frame", 0, "pose at 1-based frame `n` of -anim, at t=(n-1)/fps; excludes -t")
	}
	return c
}

// validate checks the shared flags after fs is parsed and records which pose flag was given.
func (c *common) validate(fs *flag.FlagSet) error {
	if c.ss < 1 || c.ss > maxSS {
		return usagef("-ss must be between 1 and %d, got %d", maxSS, c.ss)
	}
	if c.msaa != 0 && c.msaa != 1 && c.msaa != 4 {
		return usagef("-msaa must be 0, 1 or 4, got %d", c.msaa)
	}
	if c.renders {
		switch strings.ToLower(strings.TrimSpace(c.fxaa)) {
		case "auto":
			c.fxaaMode = render.FXAAAuto
		case "on":
			c.fxaaMode = render.FXAAOn
		case "off":
			c.fxaaMode = render.FXAAOff
		default:
			return usagef("-fxaa must be auto, on or off, got %q", c.fxaa)
		}
		if c.fogShadowSamples < 0 || c.fogShadowSamples > render3d.MaxFogVolumeShadowSamples {
			return usagef("-fog-shadow-samples must be between 0 and %d, got %d", render3d.MaxFogVolumeShadowSamples, c.fogShadowSamples)
		}
		d, err := parseDeviceFlag(c.device)
		if err != nil {
			return err
		}
		c.device = d
	}
	if c.fps < 1 || c.fps > anim.MaxFPS {
		return usagef("-fps must be between 1 and %d, got %d", anim.MaxFPS, c.fps)
	}
	if c.anim == "" {
		var flags []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "fps" || f.Name == "loop" {
				flags = append(flags, "-"+f.Name)
			}
		})
		switch len(flags) {
		case 1:
			return usagef("%s needs -anim, the cutscene it times", flags[0])
		case 2:
			return usagef("%s need -anim, the cutscene they time", strings.Join(flags, " and "))
		}
	}
	if !render.ValidShadowRes(c.shadow) {
		return usagef("-shadow-res must be 0 or a power of two from 16 to 8192, got %d", c.shadow)
	}
	if w, h := c.size.W*c.ss, c.size.H*c.ss; w > maxEdge || h > maxEdge {
		return usagef("-size %s with -ss %d renders at %dx%d, larger than %dx%d", c.size.String(), c.ss, w, h, maxEdge, maxEdge)
	}
	if !c.pose {
		return nil
	}
	frameSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "t":
			c.tSet = true
		case "frame":
			frameSet = true
		}
	})
	if c.tSet && frameSet {
		return usagef("-t and -frame are mutually exclusive")
	}
	if c.tSet && (c.t < 0 || math.IsNaN(c.t) || math.IsInf(c.t, 0)) {
		return usagef("-t must be a time of 0 or more seconds, got %v", c.t)
	}
	if frameSet {
		if c.frame < 1 {
			return usagef("-frame is 1-based, got %d", c.frame)
		}
		if c.anim == "" {
			return usagef("-frame needs -anim, which sets the frame rate")
		}
	}
	return nil
}

// size is a -size flag value, WxH in pixels.
type size struct{ W, H int }

func (s *size) String() string { return strconv.Itoa(s.W) + "x" + strconv.Itoa(s.H) }

func (s *size) Set(v string) error {
	ws, hs, ok := strings.Cut(strings.ToLower(v), "x")
	if !ok {
		return fmt.Errorf("want WxH, such as 960x540")
	}
	w, errW := strconv.Atoi(ws)
	h, errH := strconv.Atoi(hs)
	if errW != nil || errH != nil {
		return fmt.Errorf("want WxH with whole numbers, such as 960x540")
	}
	if w < 1 || h < 1 || w > maxEdge || h > maxEdge {
		return fmt.Errorf("width and height must be between 1 and %d", maxEdge)
	}
	s.W, s.H = w, h
	return nil
}
