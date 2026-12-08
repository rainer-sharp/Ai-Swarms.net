// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package remote

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

func caPool(t *testing.T, dir string) *x509.CertPool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, CAFile))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		t.Fatal("ca nicht lesbar")
	}
	return pool
}

func verify(t *testing.T, cert *tls.Certificate, pool *x509.CertPool, name string) error {
	t.Helper()
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	_, err = leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: name, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
	return err
}

// TestTLSAuto: eigene Zertifizierungsstelle, Zertifikat für die Adressen des
// Hubs, neu ausgestellt bei neuen Adressen, dieselbe CA nach einem Neustart (§ 8.4).
func TestTLSAuto(t *testing.T) {
	dir := t.TempDir()
	tl, err := NewTLS(config.Remote{TLS: "auto"}, dir, "Testhub")
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(filepath.Join(dir, CAKeyFile)); st.Mode().Perm() != 0o600 {
		t.Fatalf("rechte ca-schlüssel %v", st.Mode().Perm())
	}
	if err := tl.SetAddrs([]string{"192.168.1.5:7712", "172.17.0.1:7712"}); err != nil {
		t.Fatal(err)
	}
	first, _ := tl.current()
	pool := caPool(t, dir)
	for _, name := range []string{"192.168.1.5", "172.17.0.1", "testhub"} {
		if err := verify(t, first, pool, name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := verify(t, first, pool, "10.9.9.9"); err == nil {
		t.Error("fremde adresse beglaubigt")
	}
	if err := tl.SetAddrs([]string{"172.17.0.1:7712", "192.168.1.5:7712"}); err != nil {
		t.Fatal(err)
	}
	if same, _ := tl.current(); same != first {
		t.Error("gleiche adressen, neues zertifikat")
	}
	if err := tl.SetAddrs([]string{"192.168.1.5:7712", "172.17.0.1:7712", "172.18.0.1:7712"}); err != nil {
		t.Fatal(err)
	}
	if next, _ := tl.current(); next == first || verify(t, next, pool, "172.18.0.1") != nil {
		t.Error("neue adresse nicht im zertifikat")
	}
	again, err := NewTLS(config.Remote{TLS: "auto"}, dir, "testhub")
	if err != nil {
		t.Fatal(err)
	}
	if again.Info()["ca_sha256"] != tl.Info()["ca_sha256"] || tl.Info()["ca_sha256"] == nil {
		t.Fatal("neue ca nach neustart")
	}
	if off, err := NewTLS(config.Remote{}, dir, "x"); off != nil || err != nil {
		t.Fatal("tls off liefert einen anbieter")
	}
}

// TestTLSNameConstraints: Selbst mit ihrem Schlüssel kann die eigene
// Zertifizierungsstelle keine fremden Namen oder öffentlichen Adressen
// beglaubigen (§ 8.4).
func TestTLSNameConstraints(t *testing.T) {
	dir := t.TempDir()
	tl, err := NewTLS(config.Remote{TLS: "auto"}, dir, "testhub")
	if err != nil {
		t.Fatal(err)
	}
	pool := caPool(t, dir)
	for _, c := range []struct {
		dns string
		ip  string
	}{{"example.com", ""}, {"", "203.0.113.7"}, {"", "127.0.0.1"}, {"bank.testhub.example.com", ""}} {
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tmpl := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: "x"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		name := c.dns
		if c.dns != "" {
			tmpl.DNSNames = []string{c.dns}
		} else {
			tmpl.IPAddresses = []net.IP{net.ParseIP(c.ip)}
			name = c.ip
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tl.ca, &key.PublicKey, tl.caKey)
		if err != nil {
			t.Fatal(err)
		}
		if err := verify(t, &tls.Certificate{Certificate: [][]byte{der}}, pool, name); err == nil {
			t.Errorf("%s beglaubigt", name)
		}
	}
}

// TestTLSHandshake: echter Abruf über HTTPS mit der eigenen CA; ohne sie und
// mit TLS 1.1 schlägt er fehl, einfaches HTTP ebenso (§ 8.2).
func TestTLSHandshake(t *testing.T) {
	dir := t.TempDir()
	tl, err := NewTLS(config.Remote{TLS: "auto"}, dir, "testhub")
	if err != nil {
		t.Fatal(err)
	}
	if err := tl.SetAddrs([]string{"192.168.1.5:7712"}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })}
	go func() { _ = srv.Serve(tls.NewListener(ln, tl.Config())) }()
	t.Cleanup(func() { srv.Close() })
	get := func(cfg *tls.Config, scheme string) (string, error) {
		c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg}}
		resp, err := c.Get(scheme + "://" + ln.Addr().String() + "/")
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b), nil
	}
	pool := caPool(t, dir)
	if body, err := get(&tls.Config{RootCAs: pool, ServerName: "testhub"}, "https"); err != nil || body != "ok" {
		t.Fatalf("mit ca: %q %v", body, err)
	}
	if _, err := get(&tls.Config{ServerName: "testhub"}, "https"); err == nil {
		t.Fatal("ohne ca vertraut")
	}
	if _, err := get(&tls.Config{RootCAs: pool, ServerName: "testhub", MaxVersion: tls.VersionTLS11}, "https"); err == nil {
		t.Fatal("tls 1.1 angenommen")
	}
	if body, _ := get(nil, "http"); body == "ok" {
		t.Fatal("einfaches http angenommen")
	}
}

// TestTLSFiles: eigenes Zertifikat aus Dateien, erneuerte Dateien ohne
// Neustart übernommen.
func TestTLSFiles(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "hub.pem"), filepath.Join(dir, "hub.key")
	write := func(cn string) {
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tmpl := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: cn}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
		der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		kd, _ := x509.MarshalECPrivateKey(key)
		_ = os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
		_ = os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}), 0o600)
	}
	cn := func(c *tls.Certificate) string {
		l, _ := x509.ParseCertificate(c.Certificate[0])
		return l.Subject.CommonName
	}
	write("erst")
	r := config.Remote{TLS: "files", TLSCert: certFile, TLSKey: keyFile}
	tl, err := NewTLS(r, dir, "x")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	tl.now = func() time.Time { return clock }
	write("neu")
	if c, _ := tl.current(); cn(c) != "erst" {
		t.Fatal("vor der prüfzeit neu geladen")
	}
	clock = clock.Add(filesCheckEvery + time.Second)
	if c, _ := tl.current(); cn(c) != "neu" {
		t.Fatal("erneuertes zertifikat nicht übernommen")
	}
	_ = os.WriteFile(certFile, []byte("kaputt"), 0o644)
	clock = clock.Add(filesCheckEvery + time.Second)
	if c, _ := tl.current(); cn(c) != "neu" {
		t.Fatal("kaputte datei ersetzte das gültige zertifikat")
	}
	if _, err := NewTLS(config.Remote{TLS: "files", TLSCert: filepath.Join(dir, "fehlt.pem"), TLSKey: keyFile}, dir, "x"); err == nil {
		t.Fatal("fehlende datei angenommen")
	}
}
