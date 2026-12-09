param(
    [ValidateSet("all", "desktop", "android")]
    [string]$Target = "all"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$version = (Get-Content (Join-Path $root "desktop\mygo.json") -Raw | ConvertFrom-Json).version

function Assert-Tool([string]$name, [string]$hint) {
    if (-not (Get-Command $name -ErrorAction SilentlyContinue)) {
        throw "未找到 $name。$hint"
    }
}

function Build-Desktop {
    Assert-Tool "go" "请安装 Go 1.27 并加入 PATH。"
    Write-Host "==> 构建 Windows 桌面端"
    Push-Location (Join-Path $root "desktop")
    try {
        & go tool mygo build
        if ($LASTEXITCODE -ne 0) { throw "go tool mygo build 失败（exit $LASTEXITCODE）" }
    } finally {
        Pop-Location
    }

    $source = Join-Path $root "desktop\build\windows-amd64"
    if (-not (Test-Path $source)) { throw "未找到桌面端产物：$source" }
    $dest = Join-Path $root "build\desktop"
    Remove-Item $dest -Recurse -Force -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force $dest | Out-Null
    Copy-Item (Join-Path $source "*") $dest -Recurse -Force
    Write-Host "    $dest"
}

function Build-Android {
    Write-Host "==> 构建 Android release"
    Push-Location (Join-Path $root "android")
    try {
        & .\gradlew.bat :app:distRelease --console=plain
        if ($LASTEXITCODE -ne 0) { throw "Android release 构建失败（exit $LASTEXITCODE）" }
    } finally {
        Pop-Location
    }

    $apk = Join-Path $root "build\android\status-neko-$version-release.apk"
    if (-not (Test-Path $apk)) { throw "未找到 Android 产物：$apk" }
    Write-Host "    $apk"
}

if ($Target -in @("all", "desktop")) { Build-Desktop }
if ($Target -in @("all", "android")) { Build-Android }

Write-Host ""
Write-Host "完成：Status Neko $version（产物在 build\）"
