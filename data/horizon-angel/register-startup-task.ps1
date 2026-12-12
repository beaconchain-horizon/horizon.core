$ErrorActionPreference = 'Stop'
$bash = 'C:\Program Files\Git\usr\bin\bash.exe'
$rootWin = 'C:\Users\NIL STORE\Beaconchain\horizon-core'
$rootUnix = '/c/Users/NIL STORE/Beaconchain/horizon-core'
$identity = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
$command = "cd '$rootUnix' && bash scripts/02-start-horizon-monitor-v2.sh --startup"
$argument = '-lc "' + $command + '"'
$action = New-ScheduledTaskAction -Execute $bash -Argument $argument -WorkingDirectory $rootWin
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $identity
$principal = New-ScheduledTaskPrincipal -UserId $identity -LogonType Interactive -RunLevel Limited
Register-ScheduledTask -TaskName 'Horizon Angel Monitor' -Action $action -Trigger $trigger -Principal $principal -Force | Out-Null
Write-Output 'Horizon Angel Monitor logon task registered.'
