# ==============================================================================
# Anime-CMD v2.0.0 - Instalador Ultra-Ligero para Windows (Binario Nativo Go)
# Repositorio: https://github.com/HugoAleOlguin/Anime-CMD
# ==============================================================================

$ErrorActionPreference = "Continue"
$ProgressPreference = "SilentlyContinue"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

Write-Host ""
Write-Host "==========================================================" -ForegroundColor Cyan
Write-Host "      Instalador Ultra-Ligero de Anime-CMD v2.0.0         " -ForegroundColor Green
Write-Host "==========================================================" -ForegroundColor Cyan
Write-Host ""

$installDir = "$HOME\.anime"

# ------------------------------------------------------------------------------
# 1. Preparar entorno y cerrar instancias previas
# ------------------------------------------------------------------------------
Write-Host "[1/3] Preparando entorno..." -ForegroundColor Green

Get-Process -Name anime -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue

$oldPaths = @(
    "$HOME\ani-es",
    "$HOME\.anime-cmd",
    "$HOME\AppData\Local\ani-es",
    "$HOME\scoop\apps\ani-es",
    "$HOME\scoop\shims\anime.cmd",
    "$HOME\scoop\shims\anime",
    "$HOME\scoop\shims\ani-es.cmd",
    "$HOME\scoop\shims\ani-es",
    "$HOME\.local\bin\anime",
    "$HOME\.local\bin\ani-es"
)
foreach ($old in $oldPaths) {
    if (Test-Path $old) {
        Remove-Item -Path $old -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if (!(Test-Path $installDir)) {
    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
} else {
    Remove-Item -Path "$installDir\ani-es", "$installDir\anime.bat", "$installDir\ao_eps.json", "$installDir\mpv_run.log", "$installDir\*.tmp" -Force -ErrorAction SilentlyContinue
}

# ------------------------------------------------------------------------------
# Funciones auxiliares
# ------------------------------------------------------------------------------
function Find-Player {
    # 1. Buscar MPV (preferido, soporte de timestamps y reanudación exacta)
    $mpvCandidates = @(
        "$installDir\mpv.exe",
        "$env:LOCALAPPDATA\Programs\mpv\mpv.exe",
        "$env:LOCALAPPDATA\Microsoft\WinGet\Links\mpv.exe",
        "C:\Program Files\mpv\mpv.exe",
        "C:\Program Files (x86)\mpv\mpv.exe",
        "$HOME\scoop\shims\mpv.exe",
        "$HOME\scoop\apps\mpv\current\mpv.exe"
    )
    if (Get-Command mpv.exe -ErrorAction SilentlyContinue) {
        return @{ Name = "MPV"; Path = (Get-Command mpv.exe).Source }
    }
    foreach ($c in $mpvCandidates) {
        if (Test-Path $c) { return @{ Name = "MPV"; Path = $c } }
    }

    # 2. Buscar VLC (cero descargas extra si el usuario ya tiene VLC)
    $vlcCandidates = @(
        "C:\Program Files\VideoLAN\VLC\vlc.exe",
        "C:\Program Files (x86)\VideoLAN\VLC\vlc.exe",
        "$env:LOCALAPPDATA\Programs\VideoLAN\VLC\vlc.exe",
        "$HOME\scoop\shims\vlc.exe",
        "$HOME\scoop\apps\vlc\current\vlc.exe"
    )
    if (Get-Command vlc.exe -ErrorAction SilentlyContinue) {
        return @{ Name = "VLC"; Path = (Get-Command vlc.exe).Source }
    }
    foreach ($c in $vlcCandidates) {
        if (Test-Path $c) { return @{ Name = "VLC"; Path = $c } }
    }
    return $null
}

function Get-LatestMpvDownloadUrl {
    $repos = @("shinchiro/mpv-winbuild-cmake", "zhongfly/mpv-winbuild")
    foreach ($repo in $repos) {
        try {
            $api = "https://api.github.com/repos/$repo/releases/latest"
            $rel = Invoke-RestMethod -Uri $api -Headers @{ "User-Agent" = "Anime-CMD" } -TimeoutSec 12
            $asset = $rel.assets | Where-Object {
                $_.name -match '^mpv-x86_64-[0-9].*\.7z$' -and $_.name -notmatch 'v3|debug|dev'
            } | Select-Object -First 1
            if ($asset -and $asset.browser_download_url) {
                return $asset.browser_download_url
            }
        } catch {}
    }
    return $null
}

# ------------------------------------------------------------------------------
# 2. Descargar / Instalar binario nativo anime.exe (sin Python ni fzf.exe)
# ------------------------------------------------------------------------------
Write-Host ""
Write-Host "[2/3] Instalando binario nativo Anime-CMD v2.0.0..." -ForegroundColor Green

$installedExe = $false
$localExe = $null
if (![string]::IsNullOrEmpty($PSScriptRoot) -and (Test-Path "$PSScriptRoot\dist\anime.exe")) {
    $localExe = "$PSScriptRoot\dist\anime.exe"
} elseif (Test-Path ".\dist\anime.exe") {
    $localExe = ".\dist\anime.exe"
}

if ($localExe) {
    Copy-Item -Path $localExe -Destination "$installDir\anime.exe" -Force
    $installedExe = $true
    $sz = [math]::Round((Get-Item "$installDir\anime.exe").Length / 1MB, 2)
    Write-Host "  [OK] Binario local anime.exe instalado ($sz MB)." -ForegroundColor Green
} else {
    $releaseExeUrl = "https://github.com/HugoAleOlguin/Anime-CMD/releases/latest/download/anime.exe"
    Write-Host "  [*] Descargando anime.exe (binario unico, sin Python ni fzf)..." -ForegroundColor Cyan
    try {
        Invoke-WebRequest -Uri $releaseExeUrl -OutFile "$installDir\anime.exe" -UseBasicParsing -TimeoutSec 45
        if ((Test-Path "$installDir\anime.exe") -and (Get-Item "$installDir\anime.exe").Length -gt 1500000) {
            $installedExe = $true
            $sz = [math]::Round((Get-Item "$installDir\anime.exe").Length / 1MB, 2)
            Write-Host "  [OK] anime.exe descargado ($sz MB)." -ForegroundColor Green
        } else {
            Remove-Item -Path "$installDir\anime.exe" -Force -ErrorAction SilentlyContinue
        }
    } catch {
        Write-Host "  [ERROR] No se pudo descargar anime.exe: $_" -ForegroundColor Red
        exit 1
    }
}

# ------------------------------------------------------------------------------
# 3. Reproductor (reutiliza MPV o VLC si ya existen — cero descargas duplicadas)
# ------------------------------------------------------------------------------
Write-Host ""
Write-Host "[3/3] Verificando reproductor de video (MPV / VLC)..." -ForegroundColor Green

$foundPlayer = Find-Player
if ($foundPlayer) {
    Write-Host "  [OK] $($foundPlayer.Name) detectado en el sistema ($($foundPlayer.Path)) -> 0 MB descargados." -ForegroundColor Green
} else {
    Write-Host "  [*] No se encontro MPV ni VLC. Descargando MPV portatil (ultima version)..." -ForegroundColor Cyan
    $mpvUrl = Get-LatestMpvDownloadUrl
    if ($mpvUrl) {
        $mpv7z = "$env:TEMP\mpv_latest.7z"
        $mpvTmp = "$env:TEMP\mpv_extract"
        try {
            Remove-Item -Path $mpv7z, $mpvTmp -Recurse -Force -ErrorAction SilentlyContinue
            Invoke-WebRequest -Uri $mpvUrl -OutFile $mpv7z -UseBasicParsing -TimeoutSec 120
            New-Item -ItemType Directory -Path $mpvTmp -Force | Out-Null
            & tar -xf $mpv7z -C $mpvTmp 2>$null
            $extractedMpv = Get-ChildItem -Path $mpvTmp -Filter "mpv.exe" -Recurse -File -ErrorAction SilentlyContinue | Select-Object -First 1
            if ($extractedMpv) {
                Copy-Item -Path $extractedMpv.FullName -Destination "$installDir\mpv.exe" -Force
                Write-Host "  [OK] mpv.exe portatil instalado en $installDir." -ForegroundColor Green
            }
        } catch {
            Write-Host "  [!] No se pudo extraer MPV portatil, intentando con winget..." -ForegroundColor Yellow
            if (Get-Command winget.exe -ErrorAction SilentlyContinue) {
                & winget install --id shinchiro.mpv -e --source winget --accept-package-agreements --accept-source-agreements --silent
            }
        } finally {
            Remove-Item -Path $mpv7z, $mpvTmp -Recurse -Force -ErrorAction SilentlyContinue
        }
    } elseif (Get-Command winget.exe -ErrorAction SilentlyContinue) {
        & winget install --id shinchiro.mpv -e --source winget --accept-package-agreements --accept-source-agreements --silent
    } else {
        Write-Host "  [!] Instala MPV o VLC manualmente para reproducir video." -ForegroundColor Yellow
    }
}

# ------------------------------------------------------------------------------
# Configurar lanzador anime.cmd y PATH de usuario
# ------------------------------------------------------------------------------
$cmdLines = @(
    "@echo off",
    "setlocal",
    "set `"PATH=%~dp0;%PATH%;%LOCALAPPDATA%\Microsoft\WinGet\Links;%LOCALAPPDATA%\Programs\mpv;C:\Program Files\mpv;C:\Program Files\VideoLAN\VLC;%USERPROFILE%\scoop\shims`"",
    "`"%~dp0anime.exe`" %*",
    "exit /b %ERRORLEVEL%"
)
[System.IO.File]::WriteAllLines("$installDir\anime.cmd", $cmdLines)

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($null -eq $userPath) { $userPath = "" }
$existingParts = ($userPath -split ';') | Where-Object { $_ -ne "" -and $_.Trim() -ne $installDir }
$newCombinedPath = (@($installDir) + $existingParts) -join ';'
[Environment]::SetEnvironmentVariable("Path", $newCombinedPath, "User")
$env:Path = "$installDir;$env:Path"

Write-Host ""
Write-Host "==========================================================" -ForegroundColor Cyan
Write-Host "   Instalacion de Anime-CMD v2.0.0 completada!            " -ForegroundColor Green
Write-Host "==========================================================" -ForegroundColor Cyan
Write-Host ""
Write-Host "Abri una terminal y escribi:" -ForegroundColor Green
Write-Host "   anime" -ForegroundColor Yellow
Write-Host ""
