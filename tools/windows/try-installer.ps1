# Installs Musica for one person, then for everyone, then without the audio engine. Each time
# it uses Musica, removes it, and looks whether everything is gone. It changes the settings of
# the computer, so it is meant for the test machines of GitHub.
$ErrorActionPreference = 'Stop'
if (-not $env:CI) { throw 'This is for test machines.' }

function Assert($what, $ok) { if (-not $ok) { throw "Wrong: $what" } else { "ok: $what" } }
$setup = Resolve-Path dist\musica-windows-setup.exe
$quiet = '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART'

function Get-Kind($classes) { if (Test-Path "$classes\.muse") { (Get-Item "$classes\.muse").GetValue('') } }

function Test-Install($title, $options, $folder, $scope, $classes, $engine) {
    "--- $title"
    $before = [Environment]::GetEnvironmentVariable('Path', $scope)
    $p = Start-Process $setup "$quiet $options" -Wait -PassThru
    Assert 'the installer ends well' ($p.ExitCode -eq 0)
    $musica = "$folder\musica.exe"
    Assert 'the program is there' (Test-Path $musica)
    Assert 'terminals find it' ([Environment]::GetEnvironmentVariable('Path', $scope) -split ';' -contains $folder)
    Assert 'the audio engine is there only if it was chosen' ((Test-Path "$folder\musica-engine.exe") -eq $engine)
    Assert 'a .muse file has a kind only with the engine' ((Test-Path "$classes\Musica.Music") -eq $engine)

    $work = New-Item -ItemType Directory "$env:RUNNER_TEMP\try $title"
    & $musica version
    & $musica init "$work\song"
    & $musica check "$work\song\song.muse"
    Assert 'it checks music' ($LASTEXITCODE -eq 0)
    if ($engine) {
        & $musica render "$work\song\song.muse" "$work\song.mp3" --simple
        Assert 'it makes sound' ((Get-Item "$work\song.mp3").Length -gt 1000)
        & $musica score (Get-Item "$folder\examples\*\07-requiem.muse").FullName "$work\requiem.html" | Out-Null
        Assert 'it draws sheet music' ((Get-Item "$work\requiem.html").Length -gt 1000)
        & $musica import "$work\song.mp3" "$work\back.muse"
        Assert 'it reads a recording' (Test-Path "$work\back.muse")
    }

    if ($engine) {
        # An update keeps what a person changed or added.
        $piece = (Get-Item "$folder\examples\*\01-first-song.muse").FullName
        Set-Content $piece '// mine'
        Set-Content "$folder\examples\my-own.muse" '// mine'
        $p = Start-Process $setup "$quiet $options" -Wait -PassThru
        Assert 'installing again ends well' ($p.ExitCode -eq 0)
        Assert 'my changes are still there' ((Get-Content $piece) -eq '// mine' -and (Test-Path "$folder\examples\my-own.muse"))
        Remove-Item "$folder\examples\my-own.muse"
    }

    if ($engine) {
        $command = (Get-Item "$classes\Musica.Music\shell\play\command").GetValue('')
        Assert 'a double click starts Musica itself' ($command -eq "`"$musica`" play `"%1`"")
    }

    $p = Start-Process "$folder\unins000.exe" $quiet -Wait -PassThru
    Assert 'the uninstaller ends well' ($p.ExitCode -eq 0)
    for ($i = 0; $i -lt 20 -and (Test-Path $folder); $i++) { Start-Sleep 1 }
    Assert 'the folder is gone' (-not (Test-Path $folder))
    Assert 'the search path is as before' (([Environment]::GetEnvironmentVariable('Path', $scope) -replace ';+$') -eq ("$before" -replace ';+$'))
    Assert 'the kind of file is gone' (-not (Test-Path "$classes\Musica.Music") -and -not (Get-Kind $classes))
    Assert 'no notes of the installer are left' (-not (Test-Path ($classes -replace 'Classes$', 'Musica')))
}

# What another program or a person had set before stays theirs.
function Test-Others {
    '--- with settings of others'
    New-Item "$user\.muse" -Force | Out-Null
    Set-Item "$user\.muse" 'Other.Program'
    $path = [Environment]::GetEnvironmentVariable('Path', 'User')
    [Environment]::SetEnvironmentVariable('Path', "$own;$path", 'User')

    $p = Start-Process $setup "$quiet /CURRENTUSER" -Wait -PassThru
    Assert 'the installer ends well' ($p.ExitCode -eq 0)
    Assert 'Musica has the .muse files' ((Get-Kind $user) -eq 'Musica.Music')
    $p = Start-Process $setup "$quiet /CURRENTUSER /COMPONENTS=`"main`"" -Wait -PassThru
    Assert 'installing without the engine ends well' ($p.ExitCode -eq 0)
    Assert 'nothing offers to play without the engine' (-not (Test-Path "$user\Musica.Music"))
    Assert 'the other program has its files back' ((Get-Kind $user) -eq 'Other.Program')

    $p = Start-Process "$own\unins000.exe" $quiet -Wait -PassThru
    Assert 'the uninstaller ends well' ($p.ExitCode -eq 0)
    Assert 'the other program still has its files' ((Get-Kind $user) -eq 'Other.Program')
    Assert 'the entry of the person is still there' ([Environment]::GetEnvironmentVariable('Path', 'User') -split ';' -contains $own)
    [Environment]::SetEnvironmentVariable('Path', $path, 'User')
    Remove-Item "$user\.muse"
}

$own = "$env:LOCALAPPDATA\Programs\Musica"
$user = 'HKCU:\Software\Classes'
Test-Install 'for me' '/CURRENTUSER' $own User $user $true
Test-Install 'for everyone' '/ALLUSERS' "$env:ProgramFiles\Musica" Machine 'HKLM:\Software\Classes' $true
Test-Others
Test-Install 'without the engine' '/CURRENTUSER /COMPONENTS="main"' $own User $user $false
