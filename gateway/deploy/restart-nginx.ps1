# 清理并重启 Nginx（Windows）
# 多次 nginx.exe / reload 会累积 master 进程，旧 worker 仍用旧 upstream，导致 400/502。
#
# 用法：
#   .\gateway\deploy\restart-nginx.ps1 -NginxHome G:\nginx-1.31.2

param(
    [Parameter()]
    [string]$NginxHome = "G:\nginx-1.31.2"
)

$ErrorActionPreference = "Stop"

$nginxHome = (Resolve-Path $NginxHome).Path
$nginxExe = Join-Path $nginxHome "nginx.exe"
$srcConf = (Resolve-Path (Join-Path $PSScriptRoot "nginx.conf")).Path
$dstConf = Join-Path $nginxHome "conf\nginx.conf"

if (-not (Test-Path $nginxExe)) {
    throw "nginx.exe not found: $nginxExe"
}

Write-Host "=== Nginx clean restart ===" -ForegroundColor Cyan
Write-Host "Copy config: $srcConf -> $dstConf"
Copy-Item $srcConf $dstConf -Force

Push-Location $nginxHome
try {
    & $nginxExe -t
    if ($LASTEXITCODE -ne 0) { throw "nginx -t failed" }

    Write-Host "Stopping existing nginx processes..."
    & $nginxExe -s quit 2>$null
    Start-Sleep -Seconds 2

    $remaining = @(Get-Process nginx -ErrorAction SilentlyContinue)
    if ($remaining.Count -gt 0) {
        Write-Host "Force stopping $($remaining.Count) nginx process(es)..." -ForegroundColor Yellow
        $remaining | Stop-Process -Force
        Start-Sleep -Seconds 1
    }

    Write-Host "Starting nginx..."
    & $nginxExe
    Start-Sleep -Seconds 1

    $count = @(Get-Process nginx -ErrorAction SilentlyContinue).Count
    Write-Host "nginx processes: $count (expect 2 on Windows: master + 1 worker)" -ForegroundColor Green

    Write-Host "Testing http://127.0.0.1:8080/health ..."
    $health = curl.exe -s http://127.0.0.1:8080/health
    Write-Host $health
    if ($health -notmatch '"service"\s*:\s*"gateway"') {
        Write-Warning "8080 health is not Gateway. Check Gateway cluster on 9081-9083 and error.log"
    }
}
finally {
    Pop-Location
}
