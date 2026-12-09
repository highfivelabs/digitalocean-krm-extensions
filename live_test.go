// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

//go:build live

package extensions

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

// The kinds hack/live/live.yaml lists, against the real API: create,
// update, drift repair, delete. Compiled only with -tags live, and skips,
// saying why, unless KRM_LIVE=1 and credentials are found.
// Results go to hack/live/records.json, which sets each kind's readiness.
func TestEveryKindLive(t *testing.T) {
	setThrowawayCert(t)
	kindtest.Live(t, Types, Vendor, Hooks, liveYAML)
}

// Deletes every live-test leftover (KRM_LIVE=1 KRM_LIVE_SWEEP=1).
func TestLiveSweep(t *testing.T) {
	kindtest.LiveSweep(t, Vendor, liveYAML)
}

// setThrowawayCert puts a new self-signed certificate and its key in the
// environment, for the Certificate kind's {{env:...}} templates. The pair is
// worth nothing and is gone with the process; recordings scrub both.
func setThrowawayCert(t *testing.T) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "hfl-live.example.com"},
		DNSNames:     []string{"hfl-live.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	cert, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HFL_LIVE_TLS_CERT", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})))
	t.Setenv("HFL_LIVE_TLS_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})))
}
