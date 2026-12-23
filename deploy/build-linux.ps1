$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$outputDirectory = Join-Path $repoRoot "dist"
$outputFile = Join-Path $outputDirectory "ai-public-station"

New-Item -ItemType Directory -Force -Path $outputDirectory | Out-Null
$env:CGO_ENABLED = "0"
$env:GOOS = "linux"
$env:GOARCH = "amd64"

Push-Location $repoRoot
try {
    go build -trimpath -ldflags "-s -w" -o $outputFile ./cmd/server
    if ($LASTEXITCODE -ne 0) {
        throw "Linux cross-build failed with exit code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}

Write-Host "Built $outputFile"
