# Windows PowerShell: 启动多 Gateway 实例（配合 Nginx :8080 负载均衡）
#
# 用法：
#   .\gateway\deploy\start-cluster.ps1
#   .\gateway\deploy\start-cluster.ps1 -InstanceCount 3 -BasePort 9081
#
# 注意：请使用命名参数。不要写成 `.\start-cluster.ps1 3 908`，
#       那会把 908 当成 BasePort，实际只会监听 908/909/910。
#
# 端口规划：
#   Nginx :8080  |  Gateway :9081+  |  Admin :8081  |  Billing :8082

param(
    [Parameter()]
    [Alias("instances")]
    [ValidateRange(1, 64)]
    [int]$InstanceCount = 3,

    [Parameter()]
    [Alias("startPort")]
    [ValidateRange(1024, 65535)]
    [int]$BasePort = 9081
)

$ErrorActionPreference = "Stop"

if ($BasePort -in 8081, 8082) {
    throw "BasePort $BasePort conflicts with Admin(8081)/Billing(8082). Use 9081+ instead."
}
if ($BasePort -ge 8080 -and $BasePort -le 8099) {
    Write-Warning "BasePort $BasePort is in 808x range. Cluster Gateway should use 9081+ to avoid Admin/Billing."
}
if ($BasePort -ge 900 -and $BasePort -le 999) {
    throw "BasePort $BasePort looks like a typo. Did you mean 9081? Use: -BasePort 9081"
}

$gatewayDir = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$endPort = $BasePort + $InstanceCount - 1

Write-Host "=== ArkGateway Cluster Launcher ===" -ForegroundColor Cyan
Write-Host "Instances: $InstanceCount | BasePort: $BasePort | Ports: $BasePort-$endPort" -ForegroundColor Yellow
Write-Host "Nginx entry: http://127.0.0.1:8080 -> Gateway backends $BasePort-$endPort" -ForegroundColor Yellow
Write-Host "Ensure nginx.conf upstream lists 127.0.0.1:$BasePort .. 127.0.0.1:$endPort" -ForegroundColor DarkYellow
Write-Host ""

Write-Host "[1/3] Building gateway..." -ForegroundColor Cyan
Push-Location $gatewayDir
go build -o gateway.exe ./cmd/gateway
if ($LASTEXITCODE -ne 0) {
    Pop-Location
    throw "go build failed"
}
Pop-Location
Write-Host "  Build OK" -ForegroundColor Green

Write-Host "[2/3] Starting $InstanceCount Gateway instances..." -ForegroundColor Cyan

$processes = @()
for ($i = 0; $i -lt $InstanceCount; $i++) {
    $port = $BasePort + $i
    $pprofPort = 6061 + $i
    $gatewayAddr = ":$port"
    $pprofAddr = "127.0.0.1:$pprofPort"

    # 为每个实例单独注入环境变量，避免 Start-Process 继承/覆盖问题
    $cmd = "set GATEWAY_ADDR=$gatewayAddr&& set GATEWAY_PPROF_ADDR=$pprofAddr&& cd /d `"$gatewayDir`"&& gateway.exe"
    $proc = Start-Process -FilePath "cmd.exe" `
        -ArgumentList "/c", $cmd `
        -PassThru `
        -WindowStyle Minimized

    $processes += [PSCustomObject]@{
        Process = $proc
        Port    = $port
        Pprof   = $pprofPort
    }
    Write-Host "  Instance $($i + 1): pid=$($proc.Id) GATEWAY_ADDR=$gatewayAddr pprof=:$pprofPort" -ForegroundColor Green
    Start-Sleep -Milliseconds 500
}

Write-Host "[3/3] Waiting for Gateway health on expected ports..." -ForegroundColor Cyan

$maxWaitSec = 30
foreach ($item in $processes) {
    if ($item.Process.HasExited) {
        Write-Host "  WARNING: pid=$($item.Process.Id) exited before ready (port $($item.Port))" -ForegroundColor Red
        continue
    }

    $ready = $false
    for ($t = 0; $t -lt $maxWaitSec; $t++) {
        try {
            $response = Invoke-WebRequest -Uri "http://127.0.0.1:$($item.Port)/health" -TimeoutSec 2 -UseBasicParsing -ErrorAction Stop
            if ($response.StatusCode -eq 200 -and $response.Content -match '"service"\s*:\s*"gateway"') {
                Write-Host "  :$($item.Port) ready (gateway)" -ForegroundColor Green
                $ready = $true
                break
            }
            Write-Host "  :$($item.Port) responded but not Gateway: $($response.Content)" -ForegroundColor Red
            break
        } catch {
            Start-Sleep -Seconds 1
        }
    }
    if (-not $ready) {
        Write-Host "  :$($item.Port) NOT ready after ${maxWaitSec}s" -ForegroundColor Red
    }
}

Write-Host ""
Write-Host "=== Cluster Ready ===" -ForegroundColor Cyan
Write-Host ""
Write-Host "Verify (must show service=gateway):" -ForegroundColor Yellow
for ($i = 0; $i -lt $InstanceCount; $i++) {
    $port = $BasePort + $i
    Write-Host "  curl.exe http://127.0.0.1:$port/health"
}
Write-Host ""
Write-Host "Via Nginx:" -ForegroundColor Yellow
Write-Host "  curl.exe http://127.0.0.1:8080/health"
Write-Host ""
Write-Host "Load test:" -ForegroundColor Yellow
Write-Host "  go run ./cmd/pprof-capture -gateway http://127.0.0.1:8080 -concurrency 500 ..."
Write-Host ""
Write-Host "Stop all Gateway instances:" -ForegroundColor Yellow
Write-Host "  Get-Process gateway | Stop-Process"
