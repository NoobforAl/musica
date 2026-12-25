# Installs Musica, uses it, removes it, and looks whether everything is gone. It changes the
# settings of the person who runs it, so it is meant for the test machines of GitHub.
$ErrorActionPreference = 'Stop'
if (-not $env:CI) { throw 'This is for test machines.' }

function Assert($what, $ok) { if (-not $ok) { throw "Wrong: $what" } else { "ok: $what" } }
function UserPath { [Environment]::GetEnvironmentVariable('Path', 'User') }
$folder = "$env:LOCALAPPDATA\Programs\Musica"
$before = UserPath

$setup = Resolve-Path dist\musica-windows-setup.exe
$p = Start-Process $setup '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER' -Wait -PassThru
Assert 'the installer ends well' ($p.ExitCode -eq 0)
$musica = "$folder\musica.exe"
Assert 'the program is there' (Test-Path $musica)
Assert 'terminals find it' ((UserPath) -split ';' -contains $folder)
Assert 'a .muse file has a kind' ((Get-ItemPropertyValue 'HKCU:\Software\Classes\.muse' '(default)') -eq 'Musica.Music')

$work = New-Item -ItemType Directory "$env:RUNNER_TEMP\try a song"
& $musica version
& $musica init "$work\song"
& $musica render "$work\song\song.muse" "$work\song.mp3" --simple
Assert 'it makes sound' ((Get-Item "$work\song.mp3").Length -gt 1000)
& $musica score "$folder\examples\07-requiem.muse" "$work\requiem.html" | Out-Null
Assert 'it draws sheet music' ((Get-Item "$work\requiem.html").Length -gt 1000)

$p = Start-Process "$folder\unins000.exe" '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART' -Wait -PassThru
Assert 'the uninstaller ends well' ($p.ExitCode -eq 0)
for ($i = 0; $i -lt 20 -and (Test-Path $musica); $i++) { Start-Sleep 1 }
Assert 'the program is gone' (-not (Test-Path $musica))
Assert 'the search path is as before' ((UserPath).TrimEnd(';') -eq "$before".TrimEnd(';'))
Assert 'the kind of file is gone' (-not (Test-Path 'HKCU:\Software\Classes\Musica.Music'))
