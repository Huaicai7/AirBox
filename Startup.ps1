param([switch]$Disable)
$ErrorActionPreference = 'Stop'
$exe = Join-Path $PSScriptRoot 'AirBox.exe'
$link = Join-Path ([Environment]::GetFolderPath('Startup')) 'AirBox.lnk'
$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut($link)
if ((Test-Path -LiteralPath $link) -and $shortcut.TargetPath -ne $exe) {
    throw 'The AirBox startup shortcut points to another application.'
}
if ($Disable) {
    if (Test-Path -LiteralPath $link) { Remove-Item -LiteralPath $link }
    return
}
if (!(Test-Path -LiteralPath $exe)) { throw 'Build AirBox.exe first.' }
$shortcut.TargetPath = $exe
$shortcut.Arguments = '--background'
$shortcut.WorkingDirectory = $PSScriptRoot
$shortcut.Description = 'AirBox LAN sharing'
$shortcut.Save()
$shell.CreateShortcut($link) | Select-Object TargetPath,Arguments
