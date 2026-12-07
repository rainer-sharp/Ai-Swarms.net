// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Unter Windows startet eine geplante Aufgabe den Knoten beim Hochfahren,
// als der einrichtende Benutzer ohne gespeichertes Kennwort (S4U) und ohne
// Fenster; alle Aufgaben liegen im Ordner \AI-Swarms.net\ (docs/installation.md).
const taskFolder = `\AI-Swarms.net\`

// windowsBinDir: Programmordner des Benutzers, ohne Administratorrechte
// beschreibbar.
func windowsBinDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(base, "Programs", "AI-Swarms.net")
}

// taskLog: Protokolldatei neben der Konfiguration; eine geplante Aufgabe hat
// keine Konsole.
func taskLog(cfgPath string) string {
	return filepath.Join(filepath.Dir(cfgPath), "swarmainet.log")
}

// psQuote setzt einen Wert in einfache PowerShell-Anführungszeichen.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// taskScript: PowerShell-Skript, das mit Administratorrechten die Aufgabe
// und eine Firewall-Regel anlegt und den Knoten (neu) startet. Fehler landen
// in errFile, damit setup sie anzeigen kann.
func taskScript(name, exe, cfgPath, logPath, account, errFile string) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	w("$ErrorActionPreference = 'Stop'")
	w("trap { $_ | Out-File -Encoding utf8 -FilePath %s; exit 1 }", psQuote(errFile))
	w("$exe = %s", psQuote(exe))
	w("$folder = %s", psQuote(taskFolder))
	w("$name = %s", psQuote(name))
	w("$rule = %s", psQuote("AI-Swarms.net ("+name+")"))
	// Windows zerlegt die Argumente wie CommandLineToArgvW; Pfade mit
	// Leerzeichen stehen in doppelten Anführungszeichen.
	w("$arg = %s", psQuote(fmt.Sprintf(`run -config "%s" -log "%s"`, cfgPath, logPath)))
	w("$action = New-ScheduledTaskAction -Execute $exe -Argument $arg -WorkingDirectory %s", psQuote(filepath.Dir(cfgPath)))
	w("$trigger = New-ScheduledTaskTrigger -AtStartup")
	w("$principal = New-ScheduledTaskPrincipal -UserId %s -LogonType S4U -RunLevel Limited", psQuote(account))
	w("$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable " +
		"-ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) -MultipleInstances IgnoreNew")
	w("Stop-ScheduledTask -TaskPath $folder -TaskName $name -ErrorAction SilentlyContinue")
	// Der alte Knoten beendet sich geordnet und hält seine Ports noch einige
	// Sekunden, nachdem die Aufgabe schon als beendet gilt; ein neuer Knoten
	// fände sie belegt. Darum auf den Prozess warten, notfalls hart beenden.
	w("$state = { (Get-ScheduledTask -TaskPath $folder -TaskName $name -ErrorAction SilentlyContinue).State }")
	w("$procs = { @(Get-CimInstance Win32_Process -Filter \"Name like 'swarmainet%%'\" | Where-Object { $_.CommandLine -and $_.CommandLine.Contains($arg) }) }")
	w("for ($i = 0; $i -lt 60 -and (& $procs).Count -gt 0; $i++) { Start-Sleep -Milliseconds 500 }")
	w("& $procs | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }")
	w("Register-ScheduledTask -TaskPath $folder -TaskName $name -Action $action -Trigger $trigger -Principal $principal -Settings $settings " +
		"-Description 'AI-Swarms.net-Knoten, angelegt von swarmainet setup' -Force | Out-Null")
	// Eingehende Verbindungen nur in privaten und Domänennetzen; eine
	// Aufgabe ohne Fenster kann die Rückfrage der Firewall nicht zeigen.
	w("Get-NetFirewallRule -DisplayName $rule -ErrorAction SilentlyContinue | Remove-NetFirewallRule")
	w("New-NetFirewallRule -DisplayName $rule -Direction Inbound -Program $exe -Action Allow -Profile Private,Domain | Out-Null")
	w("Start-ScheduledTask -TaskPath $folder -TaskName $name")
	w("for ($i = 0; $i -lt 20 -and (& $state) -ne 'Running'; $i++) { Start-Sleep -Milliseconds 500 }")
	// Ein Knoten, der nicht starten kann (etwa belegte Ports), endet in dieser Zeit.
	w("Start-Sleep -Seconds 3")
	w("if ((& $state) -ne 'Running') { throw 'Die geplante Aufgabe startet nicht; Protokoll und Aufgabenplanung prüfen.' }")
	return b.String()
}

// addUserPath: PowerShell-Befehl, der dir an den PATH des Benutzers hängt,
// falls er fehlt (wirkt in neuen Fenstern).
func addUserPath(dir string) string {
	return "$d = " + psQuote(dir) + "; $p = [Environment]::GetEnvironmentVariable('Path', 'User'); " +
		"if (($p -split ';') -notcontains $d) { [Environment]::SetEnvironmentVariable('Path', (($p, $d) | Where-Object { $_ }) -join ';', 'User') }"
}

// encodePS kodiert ein Skript für powershell -EncodedCommand (UTF-16LE,
// Base64); so braucht es kein Quoting über Start-Process hinweg.
func encodePS(script string) string {
	u := utf16.Encode([]rune(script))
	buf := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(buf[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// installTask legt die geplante Aufgabe mit einer Rückfrage der
// Benutzerkontensteuerung an und startet den Knoten.
func installTask(e *setupEnv, name, exe, cfgPath string) error {
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	errFile := filepath.Join(os.TempDir(), "swarmainet-setup-"+hex.EncodeToString(suffix)+".txt")
	defer os.Remove(errFile)
	script := taskScript(name, exe, cfgPath, taskLog(cfgPath), e.user, errFile)
	outer := "$p = Start-Process powershell -Verb RunAs -Wait -PassThru -WindowStyle Hidden " +
		"-ArgumentList '-NoProfile','-ExecutionPolicy','Bypass','-EncodedCommand','" + encodePS(script) + "'; exit $p.ExitCode"
	fmt.Fprintln(e.out, "Die Benutzerkontensteuerung fragt jetzt nach Administratorrechten für Aufgabe und Firewall-Regel.")
	if err := e.run("powershell", "-NoProfile", "-Command", outer); err != nil {
		if msg, rerr := os.ReadFile(errFile); rerr == nil && len(msg) > 0 {
			return fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(string(msg), "\xef\xbb\xbf")))
		}
		return err
	}
	fmt.Fprintf(e.out, "Geplante Aufgabe %s%s eingerichtet und gestartet; Protokoll: %s\n", taskFolder, name, taskLog(cfgPath))
	return nil
}
