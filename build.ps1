[CmdletBinding()]
param(
    [string]$OutputDirectory = (Join-Path $PSScriptRoot '..\Telegrammost-build'),
    [string]$Go = 'go',
    [string]$Node = 'node',
    [string]$Python = 'python',
    [string]$Version = 'dev',
    [switch]$SkipTests,
    [switch]$Clean
)
$ErrorActionPreference = 'Stop'
if ($Version -ne 'dev' -and $Version -notmatch '^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$') {
    throw 'Version must be dev or a version such as v1.2.3 or v1.2.3-beta.1.'
}
$sourceRoot = [IO.Path]::GetFullPath($PSScriptRoot)
$outputRoot = [IO.Path]::GetFullPath($OutputDirectory)
if ($outputRoot.Equals($sourceRoot, [StringComparison]::OrdinalIgnoreCase) -or $outputRoot.StartsWith($sourceRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Build output must be outside the source directory.'
}
New-Item -ItemType Directory -Force -Path $outputRoot, (Join-Path $outputRoot 'test') | Out-Null
$resource = Join-Path $sourceRoot 'cmd\telegrammost\resource_windows_amd64.syso'
if (Test-Path -LiteralPath $resource) { throw "Unexpected generated resource already exists: $resource" }
$envNames = @('GOCACHE','GOMODCACHE','GOOS','GOARCH','CGO_ENABLED','GOTOOLCHAIN')
$savedEnvironment = @{}
foreach ($name in $envNames) { $savedEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, 'Process') }
Push-Location $sourceRoot
try {
    $env:GOCACHE = Join-Path $outputRoot '.cache\go-build'
    $env:GOMODCACHE = Join-Path $outputRoot '.cache\go-mod'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $env:GOTOOLCHAIN = 'local'
    & $Go version
    if ($LASTEXITCODE -ne 0) { throw 'Go is unavailable.' }
    if (!$SkipTests) {
        & $Go test -mod=vendor ./...
        if ($LASTEXITCODE -ne 0) { throw 'Go tests failed.' }
        & $Go vet -mod=vendor ./...
        if ($LASTEXITCODE -ne 0) { throw 'Go vet failed.' }
        & $Node tools/test-js.cjs
        if ($LASTEXITCODE -ne 0) { throw 'JavaScript tests failed.' }
    }
    & $Python tools/build_icon_resource.py internal/assets/web/app.ico $resource
    if ($LASTEXITCODE -ne 0) { throw 'Icon resource generation failed.' }
    $buildArgs = @('build','-mod=vendor','-trimpath','-buildvcs=false','-ldflags',"-H=windowsgui -X telegrammost/internal/buildinfo.Version=$Version",'-o',(Join-Path $outputRoot 'Telegrammost.exe'))
    if ($Clean) { $buildArgs += '-a' }
    $buildArgs += './cmd/telegrammost'
    & $Go @buildArgs
    if ($LASTEXITCODE -ne 0) { throw 'Build failed.' }
    $exe = Join-Path $outputRoot 'Telegrammost.exe'
    $hash = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  Telegrammost.exe" | Set-Content -Encoding ASCII (Join-Path $outputRoot 'SHA256SUMS.txt')
    Copy-Item -LiteralPath (Join-Path $sourceRoot 'THIRD_PARTY_NOTICES.md') -Destination $outputRoot
    $licenses = Join-Path $outputRoot 'licenses'
    New-Item -ItemType Directory -Force -Path $licenses | Out-Null
    $licenseFiles = @{
        'internal\assets\web\vendor\Mattermost-Emoji-LICENSE.txt' = 'Mattermost-Emoji-LICENSE.txt'
        'internal\assets\web\vendor\Mattermost-Emoji-NOTICE.txt' = 'Mattermost-Emoji-NOTICE.txt'
        'vendor\github.com\gorilla\websocket\LICENSE' = 'Gorilla-WebSocket-LICENSE.txt'
        'internal\assets\web\vendor\markdown-it-LICENSE.txt' = 'Markdown-it-LICENSE.txt'
        'internal\assets\native\WebView2-LICENSE.txt' = 'WebView2-LICENSE.txt'
        'internal\assets\native\WebView2-NOTICE.txt' = 'WebView2-NOTICE.txt'
        'internal\assets\native\audio\NOTICE.txt' = 'Audio-NOTICE.txt'
    }
    foreach ($entry in $licenseFiles.GetEnumerator()) {
        Copy-Item -LiteralPath (Join-Path $sourceRoot $entry.Key) -Destination (Join-Path $licenses $entry.Value)
    }
    Write-Output "Built: $exe"
    Write-Output "SHA256: $hash"
} finally {
    if (Test-Path -LiteralPath $resource) { Remove-Item -LiteralPath $resource -Force }
    foreach ($name in $envNames) { [Environment]::SetEnvironmentVariable($name, $savedEnvironment[$name], 'Process') }
    Pop-Location
}
