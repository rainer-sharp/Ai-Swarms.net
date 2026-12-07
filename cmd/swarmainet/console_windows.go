// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import "golang.org/x/sys/windows"

// Die Ausgaben sind UTF-8; ohne Umstellung zeigt die Windows-Konsole
// Umlaute in der alten Codepage falsch an.
func init() {
	_ = windows.SetConsoleOutputCP(65001)
	_ = windows.SetConsoleCP(65001)
}
