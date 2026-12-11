[CmdletBinding()]
param(
    [ValidateSet('status', 'build', 'start')]
    [string]$Action = 'status'
)

$ErrorActionPreference = 'Stop'
$Root = [System.IO.Path]::GetFullPath($PSScriptRoot)
Set-Location -LiteralPath $Root
$env:HORIZON_HOME = $Root

function Write-Section([string]$Title) {
    Write-Host ''
    Write-Host ('========== {0} ==========' -f $Title) -ForegroundColor Cyan
}

function Get-ListenerInfo([int]$Port) {
    $listeningLines = @(& netstat.exe -ano -p tcp 2>$null | Where-Object {
        $_ -match ('^\s*TCP\s+\S+:' + $Port + '\s+\S+\s+LISTENING\s+(\d+)\s*$')
    })
    if ($listeningLines.Count -eq 0) { return $null }

    $line = [string]$listeningLines[0]
    if ($line -notmatch '(\d+)\s*$') { return $null }
    $ownerPid = [int]$Matches[1]
    $proc = Get-CimInstance Win32_Process -Filter ('ProcessId = {0}' -f $ownerPid) -ErrorAction SilentlyContinue

    $procName = 'unknown'
    $procPath = 'unknown'
    if ($null -ne $proc) {
        if ($proc.Name) { $procName = [string]$proc.Name }
        if ($proc.ExecutablePath) { $procPath = [string]$proc.ExecutablePath }
    }

    return [pscustomobject]@{
        Port = $Port
        PID = $ownerPid
        Name = $procName
        Path = $procPath
    }
}

function Test-Health([int]$Port) {
    try {
        return Invoke-RestMethod -Uri ('http://127.0.0.1:{0}/health' -f $Port) -TimeoutSec 2
    }
    catch {
        return $null
    }
}

function Invoke-Status {
    Write-Section 'HORIZON CORE - CANONICAL ROOT'
    Write-Host ('Root: {0}' -f $Root)
    $revision = (& git rev-parse --short HEAD 2>$null | Out-String).Trim()
    if ($LASTEXITCODE -eq 0) { Write-Host ('Source: {0}' -f $revision) }
    $goVersion = (& go version 2>$null | Out-String).Trim()
    if ($LASTEXITCODE -eq 0) { Write-Host ('Go: {0}' -f $goVersion) }
    Write-Host 'Build outputs: repository root; no timestamped build directories.'
    Write-Host ('Switch SQLite default: {0}' -f (Join-Path $Root 'data\horizon-switch.db'))
    Write-Host ('API SQLite default: {0}' -f (Join-Path $Root 'horizon-core-main.db'))

    Write-Section 'SERVICE PORTS'
    $ports = @(8080, 8091, 8092, 18080, 9001, 9002, 9003, 9004, 9005, 9006, 9007, 9008)
    foreach ($port in $ports) {
        $owner = Get-ListenerInfo $port
        if ($null -eq $owner) {
            Write-Host ('{0,-6} FREE' -f $port)
            continue
        }
        $health = Test-Health $port
        $state = 'LISTENING / HEALTH UNKNOWN'
        if ($null -ne $health) { $state = 'ONLINE' }
        Write-Host ('{0,-6} {1,-28} PID={2} NAME={3} PATH={4}' -f $port, $state, $owner.PID, $owner.Name, $owner.Path)
    }

    Write-Section 'ROOT BINARIES'
    $names = @('switch.exe', 'angel-node.exe', 'agent-node.exe', 'api.exe', 'authority.exe', 'chain-verify.exe', 'genesis-verify.exe')
    foreach ($name in $names) {
        $path = Join-Path $Root $name
        if (Test-Path -LiteralPath $path -PathType Leaf) {
            $item = Get-Item -LiteralPath $path
            Write-Host ('{0,-20} PRESENT {1:N1} MB' -f $name, ($item.Length / 1MB))
        }
        else {
            Write-Host ('{0,-20} MISSING' -f $name)
        }
    }
}

function Invoke-Build {
    Write-Section 'BUILD INTO THE EXISTING REPOSITORY ROOT'
    $goVersion = (& go version 2>&1 | Out-String).Trim()
    if ($goVersion -notmatch 'go1\.24(\.[0-9]+)?\b') {
        throw ('Go 1.24.x is required. Found: {0}' -f $goVersion)
    }

    $commands = @('switch', 'angel-node', 'agent-node', 'api', 'authority', 'block-produce', 'chain-verify', 'genesis-check', 'genesis-lock', 'genesis-verify', 'verifier')
    foreach ($name in $commands) {
        $target = Join-Path $Root ($name + '.exe')
        $running = @(Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object {
            $_.ExecutablePath -and $_.ExecutablePath -ieq $target
        })
        if ($running.Count -gt 0) {
            throw ('Cannot replace {0}; PID {1} is running from that exact path.' -f $target, $running[0].ProcessId)
        }
    }

    $backups = @{}
    $created = @()
    try {
        foreach ($name in $commands) {
            $target = Join-Path $Root ($name + '.exe')
            if (Test-Path -LiteralPath $target -PathType Leaf) {
                $backup = $target + '.pre-unify.bak'
                if (Test-Path -LiteralPath $backup) {
                    throw ('Backup already exists; refusing to overwrite: {0}' -f $backup)
                }
                Copy-Item -LiteralPath $target -Destination $backup
                $backups[$target] = $backup
            }
            else {
                $created += $target
            }

            Write-Host ('BUILD {0}.exe' -f $name)
            & go build -o $target ('./cmd/' + $name)
            if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $target -PathType Leaf)) {
                throw ('Build failed: {0}' -f $name)
            }
        }
    }
    catch {
        foreach ($target in $backups.Keys) {
            Copy-Item -LiteralPath $backups[$target] -Destination $target -Force
        }
        foreach ($target in $created) {
            if (Test-Path -LiteralPath $target) { Remove-Item -LiteralPath $target -Force }
        }
        throw
    }

    Write-Section 'BUILD FINGERPRINTS'
    foreach ($name in $commands) {
        $target = Join-Path $Root ($name + '.exe')
        $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $target).Hash
        Write-Host ('{0}.exe SHA256={1}' -f $name, $hash)
        & go version -m $target | Select-String -Pattern 'path\s|vcs.revision|vcs.time|vcs.modified'
    }
    Write-Host 'Build completed in the existing repository root.' -ForegroundColor Green
}

$script:StartedThisRun = @()

function Start-ChildProcess([string]$Name, [string]$Exe, [hashtable]$Variables, [string]$LogBase) {
    $saved = @{}
    foreach ($key in $Variables.Keys) {
        $saved[$key] = [Environment]::GetEnvironmentVariable($key, 'Process')
        [Environment]::SetEnvironmentVariable($key, [string]$Variables[$key], 'Process')
    }
    try {
        $stdout = Join-Path $Root ($LogBase + '.log')
        $stderr = Join-Path $Root ($LogBase + '.err')
        $process = Start-Process -FilePath $Exe -WorkingDirectory $Root -WindowStyle Hidden -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru
        $entry = [pscustomobject]@{ PID = $process.Id; Path = $Exe; Name = $Name }
        $script:StartedThisRun += $entry
        Add-Content -LiteralPath (Join-Path $Root '.horizon-runtime-pids.txt') -Value ("{0}`t{1}`t{2}" -f $process.Id, $Name, $Exe)
        Write-Host ('Started {0} PID={1}' -f $Name, $process.Id)
    }
    finally {
        foreach ($key in $Variables.Keys) {
            [Environment]::SetEnvironmentVariable($key, $saved[$key], 'Process')
        }
    }
}

function Wait-Health([int]$Port, [string]$Field, [string]$Expected) {
    for ($i = 0; $i -lt 20; $i++) {
        $result = Test-Health $Port
        if ($null -ne $result) {
            if ($Field -and [string]$result.$Field -ne $Expected) {
                throw ('Unexpected health identity on port {0}: expected {1}={2}' -f $Port, $Field, $Expected)
            }
            Write-Host ('Health OK :{0}' -f $Port) -ForegroundColor Green
            return
        }
        Start-Sleep -Seconds 1
    }
    throw ('Health check failed on port {0}; inspect {1}*.log and {1}*.err in the repository root.' -f $Port, $Root)
}

function Invoke-Start {
    Write-Section 'START FROM THE SINGLE REPOSITORY ROOT'
    foreach ($name in @('switch.exe', 'angel-node.exe', 'agent-node.exe')) {
        if (!(Test-Path -LiteralPath (Join-Path $Root $name) -PathType Leaf)) {
            throw ('Required executable is missing: {0}. Build it first.' -f $name)
        }
    }

    $reservedPorts = @(9001, 9002, 9003, 9004, 9005, 9006, 9007, 9008, 8091, 8092, 18080)
    $busy = @()
    foreach ($port in $reservedPorts) {
        $owner = Get-ListenerInfo $port
        if ($null -ne $owner) {
            $busy += ('port {0}: PID {1} ({2})' -f $port, $owner.PID, $owner.Path)
        }
    }
    if ($busy.Count -gt 0) {
        throw ('Services already occupy reserved ports; no process was started:`n{0}' -f ($busy -join "`n"))
    }

    $engine = $env:DB_ENGINE
    if ([string]::IsNullOrWhiteSpace($engine)) { $engine = 'sqlite' }
    if ($engine -eq 'sqlite') {
        $dbPath = $env:SWITCH_DB
        if ([string]::IsNullOrWhiteSpace($dbPath)) { $dbPath = Join-Path $Root 'data\horizon-switch.db' }
        if (![System.IO.Path]::IsPathRooted($dbPath)) { $dbPath = Join-Path $Root $dbPath }
        $dbPath = [System.IO.Path]::GetFullPath($dbPath)
        if (!(Test-Path -LiteralPath $dbPath -PathType Leaf)) {
            throw ('Switch database does not exist: {0}. No empty database will be created.' -f $dbPath)
        }
    }
    elseif ($engine -eq 'postgres') {
        if ([string]::IsNullOrWhiteSpace($env:DB_DSN)) { throw 'DB_ENGINE=postgres requires DB_DSN.' }
        $dbPath = $null
    }
    else {
        throw ('Unsupported DB_ENGINE: {0}' -f $engine)
    }

    if ([string]::IsNullOrWhiteSpace($env:ADMIN_TOKEN) -or $env:ADMIN_TOKEN.Length -lt 32) {
        throw 'ADMIN_TOKEN must be supplied by the operator and contain at least 32 characters.'
    }

    $env:DB_ENGINE = $engine
    if ($engine -eq 'sqlite') { $env:SWITCH_DB = $dbPath }
    $env:SWITCH_PORT = '8091'
    $env:SWITCH_BIND = '127.0.0.1'
    $env:HORIZON_HOME = $Root

    $angel = Join-Path $Root 'angel-node.exe'
    $guardian = Join-Path $Root 'agent-node.exe'
    $switchExe = Join-Path $Root 'switch.exe'
    $nodes = @(
        @{ Role = 'Merkle'; Port = '9001' },
        @{ Role = 'Hash'; Port = '9002' },
        @{ Role = 'ECDSA'; Port = '9003' },
        @{ Role = 'Type'; Port = '9004' },
        @{ Role = 'Volume'; Port = '9005' },
        @{ Role = 'Time'; Port = '9006' },
        @{ Role = 'User'; Port = '9007' }
    )

    try {
        foreach ($node in $nodes) {
            Start-ChildProcess -Name ('Angel-' + $node.Role) -Exe $angel -LogBase ('angel-' + $node.Port) -Variables @{
                HORIZON_HOME = $Root
                NODE_ROLE = $node.Role
                NODE_PORT = $node.Port
                NODE_BIND = '127.0.0.1'
            }
        }
        Start-ChildProcess -Name 'AgentGuardian' -Exe $guardian -LogBase 'agent-9008' -Variables @{
            HORIZON_HOME = $Root
            AGENT_NODE_PORT = '9008'
            AGENT_NODE_BIND = '127.0.0.1'
        }
        $switchVars = @{
            HORIZON_HOME = $Root
            SWITCH_PORT = '8091'
            SWITCH_BIND = '127.0.0.1'
            DB_ENGINE = $engine
            ADMIN_TOKEN = $env:ADMIN_TOKEN
        }
        if ($engine -eq 'sqlite') { $switchVars['SWITCH_DB'] = $dbPath }
        if ($engine -eq 'postgres') { $switchVars['DB_DSN'] = $env:DB_DSN }
        Start-ChildProcess -Name 'Horizon-Switch' -Exe $switchExe -LogBase 'switch-8091' -Variables $switchVars

        Write-Section 'HEALTH VERIFICATION'
        foreach ($node in $nodes) {
            Wait-Health -Port ([int]$node.Port) -Field 'role' -Expected $node.Role
        }
        Wait-Health -Port 9008 -Field 'role' -Expected 'AgentGuardian'
        Wait-Health -Port 8091 -Field 'service' -Expected 'horizon-switch'
        Write-Host 'Horizon Core stack started from the canonical repository root.' -ForegroundColor Green
    }
    catch {
        Write-Warning 'Startup incomplete. Stopping only the exact PIDs started by this attempt.'
        foreach ($started in $script:StartedThisRun) {
            $running = Get-CimInstance Win32_Process -Filter ('ProcessId = {0}' -f $started.PID) -ErrorAction SilentlyContinue
            if ($null -ne $running -and $running.ExecutablePath -ieq $started.Path) {
                Stop-Process -Id $started.PID -Force -ErrorAction SilentlyContinue
            }
        }
        throw
    }
}

if ($Action -eq 'status') { Invoke-Status }
elseif ($Action -eq 'build') { Invoke-Build }
elseif ($Action -eq 'start') { Invoke-Start }
