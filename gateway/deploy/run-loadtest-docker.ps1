# Run SSE load test from inside Docker network (avoids Windows Docker Desktop :8080 port-forward limits).
#
# Prerequisites:
#   docker compose up -d
#   $env:GATEWAY_API_KEY = "sk-..."
#
# Usage:
#   .\gateway\deploy\run-loadtest-docker.ps1
#   .\gateway\deploy\run-loadtest-docker.ps1 -Concurrency 500 -Target nginx
#   .\gateway\deploy\run-loadtest-docker.ps1 -Target gateway-1   # single instance, no nginx

param(
    [int]$Concurrency = 500,
    [ValidateSet("nginx", "gateway-1", "gateway-2", "gateway-3")]
    [string]$Target = "nginx",
    [int]$TimeoutSec = 180,
    [string]$Model = "",
    [string]$ApiKey = $env:GATEWAY_API_KEY
)

$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($ApiKey)) {
    throw "Set GATEWAY_API_KEY or pass -ApiKey"
}

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
$resultsDir = Join-Path $repoRoot "gateway\loadtest-results"
New-Item -ItemType Directory -Force -Path $resultsDir | Out-Null

$gatewayURL = switch ($Target) {
    "nginx" { "http://nginx" }
    default { "http://${Target}:9081" }
}

$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$jsonOut = "/results/report-$stamp.json"
$failuresOut = "/results/failures-$stamp.json"

Write-Host "=== In-network SSE load test ===" -ForegroundColor Cyan
Write-Host "Target: $gatewayURL | Concurrency: $Concurrency | Results: $resultsDir"
Write-Host ""

Push-Location $repoRoot
try {
    $args = @(
        "compose", "--profile", "loadtest", "run", "--rm",
        "-v", "${resultsDir}:/results",
        "sse-loadtest",
        "-gateway", $gatewayURL,
        "-api-key", $ApiKey,
        "-concurrency", "$Concurrency",
        "-timeout", "$TimeoutSec",
        "-body-file", "/etc/arkgateway/example_request.json",
        "-json-out", $jsonOut,
        "-failures-out", $failuresOut
    )
    if ($Model) {
        $args += @("-model", $Model)
    }
    & docker @args
    $code = $LASTEXITCODE
}
finally {
    Pop-Location
}

if ($code -ne 0) {
    Write-Host "Load test finished with failures (exit $code). See $resultsDir" -ForegroundColor Yellow
    exit $code
}

Write-Host "Report: $resultsDir\report-$stamp.json" -ForegroundColor Green
