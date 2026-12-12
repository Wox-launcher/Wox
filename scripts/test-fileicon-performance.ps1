param(
    [ValidateSet('simulated', 'native')][string]$Mode = 'simulated',
    [ValidateSet('synthetic', 'common')][string]$ExtensionSet = 'synthetic',
    [ValidateRange(1, 100000)][int]$Files = 100,
    [string]$Types = '1,10,30',
    [string]$Delays = '',
    [ValidateRange(1, 256)][int]$Callers = 1,
    [ValidateRange(1, 10000)][int]$Samples = 3,
    [switch]$CreateFiles,
    [switch]$ColdWorker,
    [switch]$FreshProcess,
    [string]$CsvDirectory = '',
    [string]$GoExecutable = 'go'
)

# Run only probe entry points, so unrelated tests cannot warm native state first.
$ErrorActionPreference = 'Stop'
$moduleDirectory = Join-Path $PSScriptRoot '..\wox.core'
$values = @{
    WOX_ICON_PERF_MODE = $Mode
    WOX_ICON_PERF_SET = $ExtensionSet
    WOX_ICON_PERF_FILES = "$Files"
    WOX_ICON_PERF_TYPES = $Types
    WOX_ICON_PERF_DELAYS = $Delays
    WOX_ICON_PERF_CALLERS = "$Callers"
    WOX_ICON_PERF_SAMPLES = "$Samples"
    WOX_ICON_PERF_CREATE_FILES = [string][int]$CreateFiles.IsPresent
    WOX_ICON_PERF_COLD_WORKER = [string][int]$ColdWorker.IsPresent
    WOX_ICON_PERF_CSV_DIR = $CsvDirectory
}
if ($CsvDirectory) { $values.WOX_ICON_PERF_CSV_DIR = [IO.Path]::GetFullPath($CsvDirectory) }
$previous = @{}
foreach ($key in $values.Keys) { $previous[$key] = [Environment]::GetEnvironmentVariable($key, 'Process') }

Push-Location $moduleDirectory
try {
    foreach ($key in $values.Keys) { [Environment]::SetEnvironmentVariable($key, $values[$key], 'Process') }
    $runs = 1
    if ($FreshProcess) {
        # Each point gets a new test process; Go compilation/startup is outside
        # the recorded query interval. ColdWorker includes first COM setup.
        $runs = $Samples
        $env:WOX_ICON_PERF_SAMPLES = '1'
        $env:WOX_ICON_PERF_COLD_WORKER = '1'
    }
    $delayPoints = @($Delays)
    if ($FreshProcess -and $Delays) { $delayPoints = $Delays.Split(',') }
    $typePoints = @($Types)
    if ($FreshProcess) { $typePoints = $Types.Split(',') }
    if ($FreshProcess -and -not $Delays) {
        $delayPoints = @('0ms')
        if ($Mode -eq 'simulated') { $delayPoints = @('0ms', '20ms') }
    }
    for ($run = 1; $run -le $runs; $run++) {
        foreach ($typePoint in $typePoints) {
            foreach ($delayPoint in $delayPoints) {
                $env:WOX_ICON_PERF_TYPES = $typePoint
                $env:WOX_ICON_PERF_DELAYS = $delayPoint
                if ($FreshProcess) { Write-Host "Fresh process sample $run/$runs types=$typePoint delay=$delayPoint" }
                & $GoExecutable test -tags=wox_fileicon_perf -run '^(TestFileTypeIconPerformance|TestFileSearchIconPerformance)$' -count=1 -v -timeout=30m ./util/fileicon ./plugin/system/file_search
                if ($LASTEXITCODE -ne 0) { throw "File icon probe failed (exit $LASTEXITCODE)" }
            }
        }
    }
} finally {
    Pop-Location
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key, $previous[$key], 'Process') }
}
