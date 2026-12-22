# SPDX-License-Identifier: AGPL-3.0-or-later
# Installiert oder aktualisiert AI-Swarms.net unter Windows aus dem neuesten Release,
# ohne Go (docs/installation.md). Prüft die Signatur der Prüfsummen (ab 0.25.0,
# mit ssh-keygen aus dem OpenSSH-Client von Windows) und die Prüfsumme, legt das Programm nach
# %LOCALAPPDATA%\Programs\AI-Swarms.net, trägt es in den PATH des Benutzers ein und
# startet `swarmainet setup`. Ist schon ein Knoten eingerichtet, startet es nur
# dessen geplante Aufgaben mit der neuen Fassung neu.
#
#   irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex
#   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1))) -Config "$HOME\test\config.yaml"
#
# Windows PowerShell 5.1 oder PowerShell 7. Umgebung: SWARMAINET_VERSION (z. B. v0.14.1).
param(
	[string]$Config = "",
	[string]$Version = $env:SWARMAINET_VERSION
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # sonst lädt Invoke-WebRequest in PowerShell 5.1 sehr langsam
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$repo = 'rainer-sharp/Ai-Swarms.net'
$taskFolder = '\AI-Swarms.net\'

# Öffentliche Release-Schlüssel, einer je Zeile (scripts/sign-release.sh init).
# Ab $firstSigned muss SHA256SUMS mit einem von ihnen signiert sein.
$firstSigned = [version]'0.25.0'
$releaseKeys = @'
# release-keys-begin
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIG5isMGZA2IGefMnJE+xJVUWbkh9U+NMzAW0cRmwZvnz AI-Swarms.net release
# release-keys-end
'@
$ns = 'swarmainet-release'

# throw statt exit: Über `irm | iex` liefe exit im Fenster des Benutzers und
# schlösse es.
function Fehler($msg) {
	throw "Fehler: $msg"
}

$cpu = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $cpu = $env:PROCESSOR_ARCHITEW6432 } # 32-Bit-PowerShell auf 64-Bit-Windows
switch ($cpu) {
	'AMD64' { $arch = 'amd64' }
	'ARM64' { $arch = 'arm64' }
	default { Fehler "Prozessor $cpu wird nicht unterstützt (nur amd64 und arm64)" }
}

if (-not $Version) {
	try {
		$Version = (Invoke-RestMethod -UseBasicParsing "https://api.github.com/repos/$repo/releases/latest").tag_name
	} catch {
		Fehler "neuestes Release nicht gefunden: $_"
	}
}
if ($Version -notmatch '^v[0-9]') { Fehler "unerwartete Version: $Version" }

$name = "swarmainet_$($Version.TrimStart('v'))_windows_$arch"
$base = "https://github.com/$repo/releases/download/$Version"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("swarmainet-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
	Write-Host "Lade AI-Swarms.net $Version (windows/$arch) ..."
	$zip = Join-Path $tmp "$name.zip"
	try {
		Invoke-WebRequest -UseBasicParsing "$base/$name.zip" -OutFile $zip
		Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS" -OutFile (Join-Path $tmp 'SHA256SUMS')
	} catch {
		Fehler "Download fehlgeschlagen: $_"
	}

	# Signatur der Prüfsummen: Ohne sie schützt SHA256SUMS nur vor kaputten
	# Downloads, nicht vor einem manipulierten Release.
	$sums = Join-Path $tmp 'SHA256SUMS'
	if ([version]($Version.TrimStart('v') -replace '-.*$', '') -ge $firstSigned) {
		$sshKeygen = (Get-Command ssh-keygen.exe -ErrorAction SilentlyContinue).Source
		if (-not $sshKeygen) {
			Fehler ('ssh-keygen fehlt; es prüft die Signatur des Releases. Einrichten unter Einstellungen > System > Optionale Features > OpenSSH-Client, ' +
				'oder als Administrator: Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0')
		}
		$sig = Join-Path $tmp 'SHA256SUMS.sig'
		try {
			Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS.sig" -OutFile $sig
		} catch {
			Fehler "$Version ist nicht signiert (SHA256SUMS.sig fehlt); nicht installiert"
		}
		$allowed = Join-Path $tmp 'allowed_signers'
		$lines = @($releaseKeys -split "\r?\n" | Where-Object { $_ -match '^ssh-ed25519 ' } | ForEach-Object { "$ns namespaces=`"$ns`" $_" })
		if ($lines.Count -eq 0) { Fehler 'kein Release-Schlüssel in diesem Skript' }
		[IO.File]::WriteAllLines($allowed, [string[]]$lines) # UTF-8 ohne BOM
		# Start-Process leitet die Datei unverändert auf stdin; eine Pipeline in
		# PowerShell 5.1 würde sie umkodieren. Pfade in Anführungszeichen, weil
		# Benutzerordner Leerzeichen enthalten können.
		$p = Start-Process -FilePath $sshKeygen -NoNewWindow -Wait -PassThru `
			-ArgumentList '-Y', 'verify', '-f', "`"$allowed`"", '-I', $ns, '-n', $ns, '-s', "`"$sig`"" `
			-RedirectStandardInput $sums -RedirectStandardOutput (Join-Path $tmp 'verify.out') -RedirectStandardError (Join-Path $tmp 'verify.err')
		if ($p.ExitCode -ne 0) { Fehler 'Signatur von SHA256SUMS ungültig; nicht installiert' }
		Write-Host 'Signatur in Ordnung.'
	} else {
		Write-Host "Hinweis: $Version ist älter als $firstSigned und nicht signiert; geprüft wird nur die Prüfsumme."
	}
	$want = $null
	foreach ($line in Get-Content $sums) {
		$f = $line -split '\s+'
		if ($f.Count -ge 2 -and $f[1].TrimStart('*') -eq "$name.zip") { $want = $f[0].ToLower() }
	}
	if (-not $want) { Fehler "$name.zip fehlt in SHA256SUMS" }
	$have = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
	if ($have -ne $want) { Fehler "Prüfsumme stimmt nicht (erwartet $want, erhalten $have)" }
	Write-Host 'Prüfsumme in Ordnung.'

	Expand-Archive -Path $zip -DestinationPath $tmp
	$bin = Join-Path $env:LOCALAPPDATA 'Programs\AI-Swarms.net'
	New-Item -ItemType Directory -Force -Path $bin | Out-Null
	$exe = Join-Path $bin 'swarmainet.exe'
	# Ein laufendes Programm lässt sich nicht ersetzen, wohl aber umbenennen;
	# es läuft bis zum Neustart als .old weiter.
	if (Test-Path $exe) {
		Remove-Item "$exe.old" -Force -ErrorAction SilentlyContinue
		if (Test-Path "$exe.old") { Fehler "$exe.old ist noch in Gebrauch; erst die laufenden Knoten neu starten" }
		Rename-Item $exe 'swarmainet.exe.old'
	}
	Copy-Item (Join-Path $tmp "$name\swarmainet.exe") $exe
	Write-Host "Installiert: $exe ($(& $exe version))"
} finally {
	Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $bin) {
	[Environment]::SetEnvironmentVariable('Path', (($userPath, $bin) | Where-Object { $_ }) -join ';', 'User')
	$env:Path += ";$bin"
	Write-Host "$bin in den PATH eingetragen (neue Fenster finden swarmainet dann direkt)."
}

# Laufende Knoten aus geplanten Aufgaben mit der neuen Fassung neu starten.
$tasks = @(Get-ScheduledTask -TaskPath $taskFolder -ErrorAction SilentlyContinue | Where-Object { $_.State -eq 'Running' })
if ($tasks.Count -gt 0) {
	$names = ($tasks | ForEach-Object { $_.TaskName }) -join ', '
	Write-Host "Starte die Aufgaben $names neu (Rückfrage der Benutzerkontensteuerung) ..."
	# Stop kehrt zurück, bevor die Instanz beendet ist; ein Start davor würde
	# wegen IgnoreNew stillschweigend verworfen. Darum warten, dann starten
	# und prüfen, dass die Aufgabe wieder läuft.
	$restart = @'
$ErrorActionPreference = 'Stop'
$failed = 0
foreach ($t in @(Get-ScheduledTask -TaskPath '\AI-Swarms.net\' | Where-Object { $_.State -eq 'Running' })) {
	$state = { (Get-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName).State }
	# Der alte Knoten hält seine Ports noch einige Sekunden, nachdem die Aufgabe
	# schon als beendet gilt; auf seinen Prozess warten, notfalls hart beenden.
	$arg = $t.Actions[0].Arguments
	$procs = { @(Get-CimInstance Win32_Process -Filter "Name like 'swarmainet%'" | Where-Object { $_.CommandLine -and $_.CommandLine.Contains($arg) }) }
	Stop-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName
	for ($i = 0; $i -lt 60 -and (& $procs).Count -gt 0; $i++) { Start-Sleep -Milliseconds 500 }
	& $procs | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
	Start-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName
	for ($i = 0; $i -lt 20 -and (& $state) -ne 'Running'; $i++) { Start-Sleep -Milliseconds 500 }
	Start-Sleep -Seconds 3 # ein Knoten, der nicht starten kann, endet in dieser Zeit
	if ((& $state) -ne 'Running') { $failed++ }
}
exit $failed
'@
	$enc = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($restart))
	try {
		$p = Start-Process powershell -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList '-NoProfile', '-ExecutionPolicy', 'Bypass', '-EncodedCommand', $enc
		if ($p.ExitCode -eq 0) { Write-Host 'Neu gestartet.' } else { Write-Host "Neustart fehlgeschlagen ($($p.ExitCode) Aufgaben laufen nicht); swarmainet setup richtet sie neu ein." }
	} catch {
		Write-Host "Nicht neu gestartet: $_"
	}
}

$defaultConfig = Join-Path $HOME '.swarmainet\config.yaml'
if (-not $Config -and (Test-Path $defaultConfig)) {
	Write-Host "Ein Knoten ist schon eingerichtet ($defaultConfig)."
	if ($tasks.Count -eq 0) { Write-Host "Laufende Aufgaben: keine; starten mit: swarmainet setup" }
	Write-Host 'Weitere Instanz: swarmainet setup -config "$HOME\<verzeichnis>\config.yaml"'
	return
}
if ($Config) {
	& $exe setup -config $Config
} else {
	& $exe setup
}
