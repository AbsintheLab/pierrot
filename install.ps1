# Installs the latest Pierrot release:
#   irm https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.ps1 | iex
# Goes to %LOCALAPPDATA%\pierrot\bin (or PIERROT_INSTALL_DIR) and adds that
# folder to the user PATH, so it needs no elevated terminal.
$ErrorActionPreference = 'Stop'
# the progress bar makes Invoke-WebRequest many times slower on PowerShell 5.1
$ProgressPreference = 'SilentlyContinue'

$url = 'https://github.com/AbsintheLab/pierrot/releases/latest/download'
$dir = if ($env:PIERROT_INSTALL_DIR) { $env:PIERROT_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'pierrot\bin' }
$arch = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture) {
    'X64' { 'amd64' }
    'Arm64' { 'arm64' }
    default { throw "unsupported architecture: $_" }
}
$bin = "pierrot-windows-$arch.exe"

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ([System.IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Force $tmp | Out-Null
try {
    Invoke-WebRequest -UseBasicParsing "$url/$bin" -OutFile "$tmp\$bin"
    Invoke-WebRequest -UseBasicParsing "$url/checksums.txt" -OutFile "$tmp\checksums.txt"

    $line = Get-Content "$tmp\checksums.txt" | Where-Object { $_ -match " $([regex]::Escape($bin))$" }
    $want = if ($line) { ($line -split ' ')[0] } else { '' }
    $got = (Get-FileHash -Algorithm SHA256 "$tmp\$bin").Hash
    if (-not $want -or $want -ne $got) { throw "checksum mismatch for $bin, nothing was installed" }

    New-Item -ItemType Directory -Force $dir | Out-Null
    Move-Item -Force "$tmp\$bin" (Join-Path $dir 'pierrot.exe')
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

$path = [Environment]::GetEnvironmentVariable('Path', 'User')
if (("$path" -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', ("$path".TrimEnd(';') + ";$dir").TrimStart(';'), 'User')
    $env:Path += ";$dir"
}
Write-Host "installed $dir\pierrot.exe"
