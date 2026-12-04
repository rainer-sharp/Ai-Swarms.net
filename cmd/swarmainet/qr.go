// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package main

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"strings"

	"rsc.io/qr"
)

// qrQuiet ist der helle Rand um den Code in Modulen. Die Norm verlangt 4;
// Kamera-Apps lesen auch 2, und der Code passt so in schmalere Fenster.
const qrQuiet = 2

// Farben fest schwarz auf weiß, damit der Code in hellen und dunklen
// Terminals gleich aussieht und nicht invertiert gelesen werden muss.
const (
	qrColor = "\x1b[30;107m"
	qrReset = "\x1b[0m"
)

// renderQR zeichnet den Code mit Halbblöcken: Jede Textzeile trägt zwei
// Modulzeilen, oben im Vordergrund ▀, unten ▄. Black ist außerhalb des
// Codes falsch, das ergibt den hellen Rand.
func renderQR(c *qr.Code) string {
	black := c.Black
	var b strings.Builder
	for y := -qrQuiet; y < c.Size+qrQuiet; y += 2 {
		b.WriteString(qrColor)
		for x := -qrQuiet; x < c.Size+qrQuiet; x++ {
			switch top, bottom := black(x, y), black(x, y+1); {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString(qrReset + "\n")
	}
	return b.String()
}

// printQR gibt text als QR-Code aus, etwa damit ein Telefon den Link abliest.
func printQR(w io.Writer, text string) error {
	c, err := qr.Encode(text, qr.L) // geringste Redundanz: lange Links bleiben lesbar
	if err != nil {
		return fmt.Errorf("qr-code: %w", err)
	}
	fmt.Fprintf(w, "\nQR-Code (%d Zeichen breit, Fenster bei Bedarf vergrößern):\n", c.Size+2*qrQuiet)
	_, err = io.WriteString(w, renderQR(c))
	return err
}

// Für das Bild gilt der Rand der Norm (4 Module); 8 Pixel je Modul reichen,
// damit Kamera und Bildschirmfoto den Code auch verkleinert noch lesen.
const (
	qrPNGQuiet = 4
	qrPNGScale = 8
)

// imageQR zeichnet den Code als Graustufenbild, schwarz auf weiß.
func imageQR(c *qr.Code) *image.Gray {
	n := (c.Size + 2*qrPNGQuiet) * qrPNGScale
	img := image.NewGray(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			v := uint8(0xFF)
			if c.Black(x/qrPNGScale-qrPNGQuiet, y/qrPNGScale-qrPNGQuiet) {
				v = 0
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}
	return img
}

// writeQRPNG schreibt text als QR-Code in eine neue PNG-Datei, nur für den
// Besitzer lesbar: Der Code enthält ein Token oder sogar den Netzschlüssel.
// Eine vorhandene Datei bleibt unberührt.
func writeQRPNG(path, text string) error {
	c, err := qr.Encode(text, qr.L)
	if err != nil {
		return fmt.Errorf("qr-code: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("qr-bild: %s gibt es schon, nicht überschrieben", path)
		}
		return fmt.Errorf("qr-bild: %w", err)
	}
	err = png.Encode(f, imageQR(c))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return fmt.Errorf("qr-bild: %w", err)
	}
	return nil
}
