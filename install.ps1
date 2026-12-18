#Requires -Version 5.1
# Installs backbone from the locally built release binaries (binaries\)
# into PREFIX (default %LOCALAPPDATA%\Programs\backbone). Run from a
# repo checkout:
#   .\install.ps1
# Rebuild the binaries first with: make binaries
$ErrorActionPreference = 'Stop'

$Version = (Get-Content (Join-Path $PSScriptRoot 'VERSION') -Raw).Trim()
$Platform = 'windows-x64'
if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') {
  Write-Error "no $Platform-arm64 release binaries in this repo yet; build them with: make binaries"
}

$Src = Join-Path $PSScriptRoot "binaries\$Platform"
$AdaptersSrc = Join-Path $PSScriptRoot "binaries\adapters\$Platform"
if (-not (Test-Path $Src -PathType Container) -or -not (Test-Path $AdaptersSrc -PathType Container)) {
  Write-Error "no release binaries at $Src / $AdaptersSrc; build them first: make binaries"
}

$Prefix = $env:PREFIX
if (-not $Prefix) { $Prefix = Join-Path $env:LOCALAPPDATA 'Programs\backbone' }
$Prefix = [System.IO.Path]::GetFullPath($Prefix)
$Root = [System.IO.Path]::GetFullPath($PSScriptRoot)
if ($Prefix -eq $Root -or $Prefix -eq [System.IO.Path]::GetPathRoot($Prefix)) {
  Write-Error "refusing to install into '$Prefix'"
}

if (Test-Path $Prefix) { Remove-Item $Prefix -Recurse -Force }
New-Item -ItemType Directory -Force -Path $Prefix | Out-Null
Copy-Item -Path (Join-Path $Src '*') -Destination $Prefix -Recurse -Force
New-Item -ItemType Directory -Force -Path (Join-Path $Prefix 'adapters') | Out-Null
Copy-Item -Path (Join-Path $AdaptersSrc '*') -Destination (Join-Path $Prefix 'adapters') -Recurse -Force

Write-Host "installed backbone $Version ($Platform) to $Prefix"
Write-Host "add it to your PATH (PowerShell):"
Write-Host "  `$env:Path = '$Prefix;' + `$env:Path"
Write-Host "or persist it for your user:"
Write-Host "  [Environment]::SetEnvironmentVariable('Path', '$Prefix;' + [Environment]::GetEnvironmentVariable('Path','User'), 'User')"
