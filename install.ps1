param(
    [switch]$Uninstall
)

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ErrorActionPreference = 'Stop'
$Repo = 'trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR'
$Binary = 'trama.exe'
$CustomDir = $env:TRAMA_INSTALL_DIR
$DefaultDir = Join-Path $env:LOCALAPPDATA 'Programs\trama'
if ($CustomDir) {
    $InstallDir = $CustomDir
} else {
    $InstallDir = $DefaultDir
}
$Version = if ($env:TRAMA_VERSION) { $env:TRAMA_VERSION } else { 'latest' }
$DownloadBase = $env:TRAMA_DOWNLOAD_BASE
$Target = Join-Path $InstallDir $Binary

function Fail([string]$Message) {
    throw $Message
}

function Get-UserPath {
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $false)
    if (-not $key) {
        return ''
    }
    try {
        $value = $key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        if ($null -eq $value) { return '' }
        return [string]$value
    } finally {
        $key.Close()
    }
}

function Set-UserPath([string]$Value) {
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
    try {
        $key.SetValue('Path', $Value, [Microsoft.Win32.RegistryValueKind]::ExpandString)
    } finally {
        $key.Close()
    }
}

function Test-UserPathEntry([string]$UserPath, [string]$Directory) {
    if (-not $UserPath) { return $false }
    $wanted = $Directory.TrimEnd('\')
    foreach ($entry in $UserPath.Split(';')) {
        if ($entry -and ($entry.TrimEnd('\') -ieq $wanted)) {
            return $true
        }
    }
    return $false
}

function Add-UserPathEntry([string]$Directory) {
    $userPath = Get-UserPath
    if (Test-UserPathEntry $userPath $Directory) {
        Add-SessionPathEntry $Directory
        return $false
    }
    $newPath = if ($userPath) { $userPath.TrimEnd(';') + ';' + $Directory } else { $Directory }
    Set-UserPath $newPath
    Add-SessionPathEntry $Directory
    Broadcast-EnvironmentChange
    return $true
}

function Remove-UserPathEntry([string]$Directory) {
    $userPath = Get-UserPath
    Remove-SessionPathEntry $Directory
    if (-not $userPath) { return $false }
    $wanted = $Directory.TrimEnd('\')
    $kept = @()
    $removed = $false
    foreach ($entry in $userPath.Split(';')) {
        if ($entry -and ($entry.TrimEnd('\') -ieq $wanted)) {
            $removed = $true
            continue
        }
        if ($entry) { $kept += $entry }
    }
    if (-not $removed) { return $false }
    Set-UserPath ($kept -join ';')
    Broadcast-EnvironmentChange
    return $true
}

function Add-SessionPathEntry([string]$Directory) {
    if (-not (Test-UserPathEntry $env:Path $Directory)) {
        $current = $env:Path
        if ($current) {
            $env:Path = $current.TrimEnd(';') + ';' + $Directory
        } else {
            $env:Path = $Directory
        }
    }
}

function Remove-SessionPathEntry([string]$Directory) {
    $wanted = $Directory.TrimEnd('\')
    $kept = @()
    foreach ($entry in $env:Path.Split(';')) {
        if ($entry -and ($entry.TrimEnd('\') -ine $wanted)) {
            $kept += $entry
        }
    }
    $env:Path = $kept -join ';'
}

function Broadcast-EnvironmentChange {
    try {
        if (-not ('Trama.Win32' -as [type])) {
            Add-Type -Namespace Trama -Name Win32 -MemberDefinition @'
[DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Auto)]
public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);
'@
        }
        $result = [UIntPtr]::Zero
        [Trama.Win32]::SendMessageTimeout([IntPtr]0xffff, 0x1A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$result) | Out-Null
    } catch {
        Write-Host 'Warning: open a new terminal or sign out to pick up the PATH change.'
    }
}

function Get-Download([string]$Base, [string]$Name, [string]$OutFile) {
    if ($Base -and (Test-Path -LiteralPath $Base -PathType Container)) {
        Copy-Item -LiteralPath (Join-Path $Base $Name) -Destination $OutFile -Force
    } else {
        Invoke-WebRequest -UseBasicParsing -Uri "$Base/$Name" -OutFile $OutFile
    }
}

try {
    if ($Uninstall) {
        if (Test-Path -LiteralPath $Target) {
            Remove-Item -LiteralPath $Target -Force
            Write-Host "Removed $Target"
        } else {
            Write-Host "Nothing to remove at $Target"
        }
        if (-not $CustomDir) {
            if (Test-Path -LiteralPath $DefaultDir) {
                $left = @(Get-ChildItem -LiteralPath $DefaultDir -Force)
                if ($left.Count -eq 0) {
                    Remove-Item -LiteralPath $DefaultDir -Force -ErrorAction SilentlyContinue
                }
            }
            Remove-UserPathEntry $DefaultDir | Out-Null
        } else {
            Remove-SessionPathEntry $InstallDir
        }
        return
    }

    $arch = $env:PROCESSOR_ARCHITECTURE
    if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
    switch ($arch.ToUpperInvariant()) {
        'AMD64' { $goArch = 'amd64' }
        'ARM64' { $goArch = 'arm64' }
        default { Fail "unsupported architecture: $arch" }
    }

    if ($DownloadBase) {
        if ($DownloadBase -match '^https://') {
            # allowed
        } elseif (Test-Path -LiteralPath $DownloadBase -PathType Container) {
            # local test/mirror folder
        } else {
            Fail 'TRAMA_DOWNLOAD_BASE must be an https URL or a local folder'
        }
    }

    if ($Version -eq 'latest') {
        if ($DownloadBase) { $Base = $DownloadBase } else { $Base = "https://github.com/$Repo/releases/latest/download" }
    } else {
        if ($DownloadBase) { $Base = $DownloadBase } else { $Base = "https://github.com/$Repo/releases/download/v$Version" }
    }

    $Name = "trama-windows-$goArch.exe"
    $Tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("trama-install-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $Tmp | Out-Null

    try {
        $BinaryPath = Join-Path $Tmp $Name
        $SumsPath = Join-Path $Tmp 'SHA256SUMS'
        Write-Host "Downloading $Name"
        Get-Download $Base $Name $BinaryPath
        Get-Download $Base 'SHA256SUMS' $SumsPath

        $line = Get-Content -LiteralPath $SumsPath | Where-Object { $_ -match ("^[0-9a-fA-F]{64}\s+\*?" + [regex]::Escape($Name) + '$') } | Select-Object -First 1
        if (-not $line) { Fail "SHA256SUMS has no entry for $Name" }
        $expected = ($line -split '\s+')[0].ToLowerInvariant()
        $actual = (Get-FileHash -LiteralPath $BinaryPath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actual -ne $expected) {
            Remove-Item -LiteralPath $BinaryPath -Force -ErrorAction SilentlyContinue
            Fail "checksum mismatch for $Name (expected $expected, got $actual)"
        }

        New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
        Copy-Item -LiteralPath $BinaryPath -Destination $Target -Force
        Write-Host "Installed $Target"

        if (-not $CustomDir) {
            if (Add-UserPathEntry $DefaultDir) {
                Write-Host 'Added the install folder to the user PATH. Open a new terminal.'
            }
        } else {
            Add-SessionPathEntry $InstallDir
        }

        $other = Get-Command trama -All -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($other -and ($other.Source -ine $Target)) {
            Write-Host "Warning: another trama is earlier in PATH: $($other.Source). Remove it or reorder PATH so $Target wins."
        }

        $git = Get-Command git -ErrorAction SilentlyContinue
        if (-not $git) {
            Write-Host 'Warning: git was not found; Trama needs git 2.30 or newer.'
        } else {
            $raw = (& git --version) 2>$null
            if ($raw -match '(\d+)\.(\d+)') {
                $major = [int]$Matches[1]
                $minor = [int]$Matches[2]
                if (($major -lt 2) -or (($major -eq 2) -and ($minor -lt 30))) {
                    Write-Host "Warning: git $($Matches[0]) is older than 2.30."
                }
            }
        }
    } finally {
        Remove-Item -LiteralPath $Tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
} catch {
    Write-Host "trama install: $($_.Exception.Message)" -ForegroundColor Red
    if ($PSCommandPath) {
        exit 1
    }
}
