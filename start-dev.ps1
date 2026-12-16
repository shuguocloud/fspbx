# FS PBX 开发环境一键启动
# 需要: MariaDB 3306 + 后端 API 48890 + 前端 Vite 8080
# 用法: 直接在仓库根目录 ./start-dev.ps1 运行

$ErrorActionPreference = "Continue"

function Test-Port {
    param([int]$Port)
    $result = netstat -ano 2>$null | Select-String ":$Port\s+.*LISTENING"
    return $null -ne $result
}

function Wait-Port {
    param([int]$Port, [int]$Timeout = 15)
    $elapsed = 0
    while ($elapsed -lt $Timeout) {
        if (Test-Port -Port $Port) { return $true }
        Start-Sleep -Seconds 1
        $elapsed++
    }
    return Test-Port -Port $Port
}

# ---------- 1. MariaDB ----------
Write-Host "==> 检查 MariaDB (3306)..." -ForegroundColor Cyan
if (-not (Test-Port -Port 3306)) {
    Write-Host "    未启动，尝试以 standalone 方式启动..." -ForegroundColor Yellow
    $mysqlBin = "D:\soft\xampp\mysql\bin\mysqld.exe"
    $mysqlIni = "D:\soft\xampp\mysql\bin\my.ini"
    Start-Process -FilePath $mysqlBin -ArgumentList "--defaults-file=$mysqlIni","--standalone","--console" -WindowStyle Hidden
    if (Wait-Port -Port 3306 -Timeout 20) {
        Write-Host "    MariaDB 已就绪 ✅" -ForegroundColor Green
    } else {
        Write-Host "    MariaDB 启动失败 ❌ 请手动启动" -ForegroundColor Red
        exit 1
    }
} else {
    Write-Host "    MariaDB 已在运行 ✅" -ForegroundColor Green
}

# ---------- 2. 后端 API ----------
Write-Host "==> 检查后端 API (48890)..." -ForegroundColor Cyan
if (-not (Test-Port -Port 48890)) {
    $backendDir = "D:\work\go\src\github.com\shuguocloud\fs\fspbx"
    $yamlPath   = "$backendDir\api\v1\fspbx\etc\fspbx-api.yaml"
    $tmpExe     = "$env:TEMP\fspbx-api-dev.exe"

    if (-not (Test-Path $tmpExe)) {
        Write-Host "    编译后端..." -ForegroundColor Yellow
        Push-Location $backendDir
        go build -o $tmpExe ./api/v1/fspbx
        Pop-Location
        if ($LASTEXITCODE -ne 0) {
            Write-Host "    编译失败 ❌" -ForegroundColor Red
            exit 1
        }
    }

    # 注意：cwd 必须是仓库根，否则 i18n 目录找不到
    # BE-071 起后端会拒绝仓库样值 JWT 密钥，本地开发显式放行（生产必须覆盖 JwtAuth.AccessSecret）
    $env:FSPBX_ALLOW_INSECURE_JWT = "1"
    Start-Process -FilePath $tmpExe -ArgumentList "-f",$yamlPath -WorkingDirectory $backendDir -WindowStyle Minimized
    if (Wait-Port -Port 48890 -Timeout 15) {
        Write-Host "    后端 API 已就绪 ✅" -ForegroundColor Green
    } else {
        Write-Host "    后端 API 启动失败 ❌" -ForegroundColor Red
    }
} else {
    Write-Host "    后端 API 已在运行 ✅" -ForegroundColor Green
}

# ---------- 3. 前端 Vite ----------
Write-Host "==> 检查前端 (8080)..." -ForegroundColor Cyan
if (-not (Test-Port -Port 8080)) {
    $frontendDir = "D:\work\go\src\github.com\shuguocloud\fs\fspbx-app"
    Start-Process -FilePath "npm.cmd" -ArgumentList "run","dev" -WorkingDirectory $frontendDir -WindowStyle Minimized
    if (Wait-Port -Port 8080 -Timeout 20) {
        Write-Host "    前端 Vite 已就绪 ✅" -ForegroundColor Green
    } else {
        Write-Host "    前端启动失败 ❌" -ForegroundColor Red
    }
} else {
    Write-Host "    前端已在运行 ✅" -ForegroundColor Green
}

Write-Host ""
Write-Host "====== 全部就绪 ======" -ForegroundColor Green
Write-Host "  后端:   http://127.0.0.1:48890"
Write-Host "  前端:   http://127.0.0.1:8080"
Write-Host "  账号:   admin / admin123"
