# Installs the latest ClaudeMate release on Windows:
#   irm https://raw.githubusercontent.com/QuantumStask/ClaudeMate/main/install.ps1 | iex
#
# CLAUDEMATE_INSTALL_DIR   where to put the program (default: %LOCALAPPDATA%\Programs\ClaudeMate)
# CLAUDEMATE_DOWNLOAD_URL  where to get the archives, for a mirror or a test

# The block keeps these settings out of the session that runs "iex". Errors are
# thrown, because "exit" would close the window.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # the progress bar slows downloads down
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $url = $env:CLAUDEMATE_DOWNLOAD_URL
    if (-not $url) { $url = 'https://github.com/QuantumStask/ClaudeMate/releases/latest/download' }
    $dir = $env:CLAUDEMATE_INSTALL_DIR
    if (-not $dir) { $dir = Join-Path $env:LOCALAPPDATA 'Programs\ClaudeMate' }

    # A 32-bit PowerShell names the real processor in the second variable.
    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    switch ($cpu) {
        'AMD64' { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "claudemate: there is no release for $cpu" }
    }

    $archive = "claudemate_windows_$arch.zip"
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("claudemate-" + [Guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "Downloading $archive"
        $zip = Join-Path $tmp $archive
        $sums = Join-Path $tmp 'checksums.txt'
        Invoke-WebRequest -UseBasicParsing -Uri "$url/$archive" -OutFile $zip
        Invoke-WebRequest -UseBasicParsing -Uri "$url/checksums.txt" -OutFile $sums

        $expected = Get-Content $sums | ForEach-Object {
            $hash, $name = $_ -split '\s+', 2
            if ($name -eq $archive) { $hash }
        }
        if (-not $expected) { throw "claudemate: checksums.txt does not list $archive" }
        if ((Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash -ne $expected) {
            throw "claudemate: the checksum of $archive does not match; nothing was installed"
        }

        Expand-Archive -LiteralPath $zip -DestinationPath $tmp
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $exe = Join-Path (Resolve-Path -LiteralPath $dir).ProviderPath 'claudemate.exe'
        try {
            Copy-Item -LiteralPath (Join-Path $tmp 'claudemate.exe') -Destination $exe -Force
        } catch {
            throw "claudemate: could not write $exe; close ClaudeMate and try again. $_"
        }
    } finally {
        Remove-Item -Recurse -Force -LiteralPath $tmp
    }

    Write-Host "Installed $(& $exe --version) to $exe"
    $dir = Split-Path $exe
    if (($env:Path -split ';') -contains $dir) {
        Write-Host 'Run: claudemate'
    } else {
        $quoted = $dir -replace "'", "''"
        Write-Host "Run: & '$($exe -replace "'", "''")'"
        Write-Host 'To run it as just "claudemate", run this line once and open a new terminal:'
        Write-Host "  [Environment]::SetEnvironmentVariable('Path', [Environment]::GetEnvironmentVariable('Path', 'User') + ';$quoted', 'User')"
    }
}
