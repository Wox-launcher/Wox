param([Parameter(Mandatory)][string]$RunnerLabel)

# Hosted runner labels can move to a new image or host CPU between nightly runs.
$osName = [System.Runtime.InteropServices.RuntimeInformation]::OSDescription
if ($IsLinux) {
    $osName = bash -c '. /etc/os-release && echo "$PRETTY_NAME"'
    $cpu = awk -F ': ' '/^model name/ {print $2; exit}' /proc/cpuinfo
    $memoryBytes = [long](awk '/^MemTotal:/ {print $2}' /proc/meminfo) * 1KB
} elseif ($IsMacOS) {
    $osName = "macOS $(sw_vers -productVersion) ($(sw_vers -buildVersion))"
    $cpu = sysctl -n machdep.cpu.brand_string
    $memoryBytes = [long](sysctl -n hw.memsize)
} elseif ($IsWindows) {
    try {
        $os = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop
        $osName = "$($os.Caption) ($($os.Version))"
        $memoryBytes = $os.TotalVisibleMemorySize * 1KB
        $cpu = (Get-CimInstance Win32_Processor -ErrorAction Stop | Select-Object -First 1).Name
    } catch {
        # Restricted runners can still report the OS, architecture and processor count.
        $cpu = $env:PROCESSOR_IDENTIFIER
    }
}

$details = @(
    $RunnerLabel
    $osName
    [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
    if ($cpu) { $cpu.Trim() }
    "$([Environment]::ProcessorCount) logical CPUs"
    if ($memoryBytes) { '{0:F1} GiB RAM' -f ($memoryBytes / 1GB) }
    if ($env:ImageVersion) { "image $env:ImageVersion" }
)
$details -join ' · '
