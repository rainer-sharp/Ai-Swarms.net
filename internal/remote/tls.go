// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package remote

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
)

// Dateien der eigenen Zertifizierungsstelle im Datenverzeichnis (§ 8.4).
const (
	CAFile    = "remote-ca.pem" // an Clients weitergeben
	CAKeyFile = "remote-ca.key" // bleibt auf dem Hub
)

// privateRanges: Nur dafür darf die eigene Zertifizierungsstelle Adressen
// beglaubigen (Namensbeschränkung, § 8.4).
var privateRanges = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// filesCheckEvery: so oft prüft der Hub höchstens, ob tls_cert oder tls_key
// erneuert wurden (etwa von einem ACME-Client).
const filesCheckEvery = time.Minute

// TLS liefert die Zertifikate der Fernadressen.
type TLS struct {
	mode              string
	dir, host         string
	certFile, keyFile string
	now               func() time.Time

	mu        sync.Mutex
	ca        *x509.Certificate
	caKey     crypto.Signer
	leaf      *tls.Certificate
	leafAddrs string
	stamp     string
	checked   time.Time
}

// NewTLS bereitet TLS nach remote.tls vor; nil bei off. host ist der
// Rechnername, den das Zertifikat bei auto zusätzlich zu den Adressen nennt.
func NewTLS(r config.Remote, dir, host string) (*TLS, error) {
	t := &TLS{mode: r.TLSMode(), dir: dir, certFile: r.TLSCert, keyFile: r.TLSKey, now: time.Now}
	if h := strings.ToLower(host); hostRe.MatchString(h) {
		t.host = h
	}
	switch t.mode {
	case "off":
		return nil, nil
	case "auto":
		return t, t.loadOrCreateCA()
	case "files":
		cert, err := tls.LoadX509KeyPair(t.certFile, t.keyFile)
		if err != nil {
			return nil, fmt.Errorf("remote.tls_cert/tls_key: %w", err)
		}
		t.leaf, t.stamp, t.checked = &cert, t.fileStamp(), t.now()
		return t, nil
	}
	return nil, fmt.Errorf("remote.tls %q unbekannt", t.mode)
}

// Config: nur TLS 1.2 und neuer (§ 8.2).
func (t *TLS) Config() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return t.current() }}
}

func (t *TLS) current() (*tls.Certificate, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.mode == "files" && t.now().Sub(t.checked) >= filesCheckEvery {
		t.checked = t.now()
		if s := t.fileStamp(); s != t.stamp {
			cert, err := tls.LoadX509KeyPair(t.certFile, t.keyFile)
			if err != nil {
				slog.Warn("fernzugriff: erneuertes zertifikat unlesbar, das bisherige bleibt", "err", err)
			} else {
				t.leaf, t.stamp = &cert, s
				slog.Info("fernzugriff: zertifikat neu geladen")
			}
		}
	}
	if t.leaf == nil {
		return nil, errors.New("noch kein zertifikat")
	}
	return t.leaf, nil
}

func (t *TLS) fileStamp() string {
	var b strings.Builder
	for _, f := range []string{t.certFile, t.keyFile} {
		data, err := os.ReadFile(f)
		if err != nil {
			b.WriteString("fehlt;")
			continue
		}
		b.WriteString(HashKey(string(data)) + ";")
	}
	return b.String()
}

// SetAddrs stellt bei auto ein Zertifikat für die Adressen aus, auf denen der
// Hub lauscht (host:port), sobald sich die Menge ändert.
func (t *TLS) SetAddrs(addrs []string) error {
	if t.mode != "auto" {
		return nil
	}
	var ips []net.IP
	for _, a := range addrs {
		h, _, err := net.SplitHostPort(a)
		if err != nil {
			h = a
		}
		if ip := net.ParseIP(h); ip != nil && !slices.ContainsFunc(ips, ip.Equal) {
			ips = append(ips, ip)
		}
	}
	slices.SortFunc(ips, func(a, b net.IP) int { return strings.Compare(a.String(), b.String()) })
	var keys []string
	for _, ip := range ips {
		keys = append(keys, ip.String())
	}
	key := strings.Join(keys, ",")
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.leaf != nil && key == t.leafAddrs {
		return nil
	}
	leaf, err := t.issueLocked(ips)
	if err != nil {
		return err
	}
	t.leaf, t.leafAddrs = leaf, key
	return nil
}

// loadOrCreateCA lädt die eigene Zertifizierungsstelle oder legt sie an:
// ECDSA P-256, zehn Jahre, darf nur Endzertifikate ausstellen und nur für
// private Adressen und den Rechnernamen (§ 8.4).
func (t *TLS) loadOrCreateCA() error {
	certPath, keyPath := filepath.Join(t.dir, CAFile), filepath.Join(t.dir, CAKeyFile)
	if certPEM, err := os.ReadFile(certPath); err == nil {
		keyPEM, err := os.ReadFile(keyPath)
		if err != nil {
			return fmt.Errorf("%s ohne %s: %w", CAFile, CAKeyFile, err)
		}
		pair, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			return fmt.Errorf("%s: %w", CAFile, err)
		}
		ca, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return err
		}
		signer, ok := pair.PrivateKey.(crypto.Signer)
		if !ok {
			return fmt.Errorf("%s: schlüssel kann nicht signieren", CAKeyFile)
		}
		t.ca, t.caKey = ca, signer
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	now := t.now()
	name := "AI-Swarms.net Hub"
	if t.host != "" {
		name += " " + t.host
	}
	permitted := []string{"invalid"} // ohne Rechnernamen: keine Namen
	if t.host != "" {
		permitted = []string{t.host}
	}
	tmpl := &x509.Certificate{
		SerialNumber:                serial(),
		Subject:                     pkix.Name{CommonName: name, Organization: []string{"AI-Swarms.net"}},
		NotBefore:                   now.Add(-time.Hour),
		NotAfter:                    now.AddDate(10, 0, 0),
		IsCA:                        true,
		BasicConstraintsValid:       true,
		MaxPathLenZero:              true,
		KeyUsage:                    x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         permitted,
		PermittedIPRanges:           privateRanges,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return err
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	t.ca, t.caKey = ca, key
	slog.Info("fernzugriff: eigene zertifizierungsstelle angelegt", "datei", certPath)
	return nil
}

// issueLocked stellt ein Endzertifikat für ips und den Rechnernamen aus,
// gültig 397 Tage (Höchstdauer, die Browser annehmen).
func (t *TLS) issueLocked(ips []net.IP) (*tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	now := t.now()
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: "AI-Swarms.net Hub"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(0, 0, 397),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  ips,
	}
	if t.host != "" {
		tmpl.DNSNames = []string{t.host}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, t.ca, &key.PublicKey, t.caKey)
	if err != nil {
		return nil, err
	}
	return &tls.Certificate{Certificate: [][]byte{der, t.ca.Raw}, PrivateKey: key}, nil
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n
}

// Info für Status und Ausgaben: Betriebsart, bei auto Datei und Fingerabdruck
// der Zertifizierungsstelle.
func (t *TLS) Info() map[string]any {
	if t == nil {
		return map[string]any{"mode": "off"}
	}
	m := map[string]any{"mode": t.mode}
	if t.mode == "auto" && t.ca != nil {
		m["ca_file"] = filepath.Join(t.dir, CAFile)
		m["ca_sha256"] = Fingerprint(t.ca.Raw)
	}
	return m
}

// Fingerprint: SHA-256 eines Zertifikats in der üblichen Schreibweise.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}
