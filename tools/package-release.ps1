[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Version,
    [Parameter(Mandatory)][string]$BuildDirectory,
    [Parameter(Mandatory)][string]$OutputDirectory
)
$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$') {
    throw 'Expected a version tag such as v1.2.3 or v1.2.3-beta.1.'
}
$buildRoot = (Resolve-Path -LiteralPath $BuildDirectory).Path
$outputRoot = [IO.Path]::GetFullPath($OutputDirectory)
$sourceRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
foreach ($protectedRoot in @($sourceRoot, $buildRoot)) {
    if ($outputRoot.Equals($protectedRoot, [StringComparison]::OrdinalIgnoreCase) -or $outputRoot.StartsWith($protectedRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
        throw 'Release output must be outside the source and build directories.'
    }
}
if (Test-Path -LiteralPath $outputRoot) {
    if (Get-ChildItem -LiteralPath $outputRoot -Force) { throw 'Release output directory must be empty.' }
}
# Only explicitly selected distribution files are packaged; caches and user data stay out.
$exe = Join-Path $buildRoot 'Telegrammost.exe'
$notices = Join-Path $buildRoot 'THIRD_PARTY_NOTICES.md'
$licenses = Join-Path $buildRoot 'licenses'
foreach ($required in @($exe, $notices, $licenses)) {
    if (!(Test-Path -LiteralPath $required)) { throw "Missing build product: $required" }
}
New-Item -ItemType Directory -Force -Path $outputRoot | Out-Null
$exeName = "Telegrammost-$Version-windows-x64.exe"
$zipName = "Telegrammost-$Version-windows-x64.zip"
Copy-Item -LiteralPath $exe -Destination (Join-Path $outputRoot $exeName)
Compress-Archive -LiteralPath $exe, $notices, $licenses -DestinationPath (Join-Path $outputRoot $zipName)
Copy-Item -LiteralPath $notices -Destination $outputRoot
$checksums = foreach ($name in @($exeName, $zipName, 'THIRD_PARTY_NOTICES.md')) {
    $hash = (Get-FileHash -LiteralPath (Join-Path $outputRoot $name) -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $name"
}
$checksums | Set-Content -LiteralPath (Join-Path $outputRoot 'SHA256SUMS.txt') -Encoding ASCII
Write-Output "Release files: $outputRoot"
