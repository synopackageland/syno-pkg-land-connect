package appaccess

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"dsmapp/internal/apps"
	"dsmapp/internal/cloudflare"

	"dsmapp/internal/provider"
)

// Activation runs under the lifecycle's state lock. An already-bound DSM
// endpoint must verify fresh TLS without trying to acquire that lock again.
func TestBoundDSMValidationUnderLifecycleLockDoesNotWrite(t *testing.T) {
	f := newFixture(t, false)
	ctx := context.Background()
	if err := f.owner.TrustDSMFirstUse(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.owner.BindTrustedDSM(ctx, apps.Public, "nas.example.com"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.store.Dir, "apps-state.json")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	err = f.store.Update(ctx, func(s *apps.State) error {
		check, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		defer cancel()
		if err := f.owner.BindTrustedDSM(check, apps.Public, "nas.example.com"); err != nil {
			return fmt.Errorf("bound endpoint reentered lifecycle lock: %w", err)
		}
		after, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !after.ModTime().Equal(before.ModTime()) {
			return errors.New("validation rewrote approval")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Each mutation goes through the production own-domain owner, then a request
// goes through its Unix proxy using a fresh TLS connection to the replacement.
func TestOwnDomainReconnectAfterDSMCertificateRotation(t *testing.T) {
	for _, rotation := range []string{"renew-same-key", "self-signed-new-key", "private-ca-new-key"} {
		t.Run(rotation, func(t *testing.T) {
			ctx := context.Background()
			f := newFixture(t, true)
			if err := f.owner.TrustDSMFirstUse(ctx); err != nil {
				t.Fatal(err)
			}
			tunnel, _, _ := realTunnel(t, f, true)
			if err := tunnel.Restore(ctx); err != nil {
				t.Fatal(err)
			}
			before, err := f.store.Load()
			if err != nil {
				t.Fatal(err)
			}
			old := f.dsm.cert.Load()
			replacement := testCertificate(t)
			if rotation != "self-signed-new-key" {
				parent := testCertificate(t)
				if rotation == "renew-same-key" {
					parent, replacement = old, old
				}
				template := *replacement.Leaf
				template.SerialNumber = big.NewInt(time.Now().UnixNano())
				template.IsCA, template.KeyUsage = false, x509.KeyUsageDigitalSignature
				key := replacement.PrivateKey.(crypto.Signer)
				der, err := x509.CreateCertificate(rand.Reader, &template, parent.Leaf, key.Public(), parent.PrivateKey)
				if err != nil {
					t.Fatal(err)
				}
				replacement = &tls.Certificate{Certificate: [][]byte{der, parent.Certificate[0]}, PrivateKey: key}
			}
			f.dsm.cert.Store(replacement)
			f.dsm.server.CloseClientConnections()
			ep := before.DSM.Public
			if code, _, err := request(t, f.store.Dir, ep.Socket, ep.Authority); err != nil || code != 200 {
				t.Fatal("running proxy refused the new certificate", code, err)
			}
			if err := tunnel.Start(ctx, cloudflare.Request{Mode: "domain"}); err != nil {
				t.Fatal("reconnect failed", err)
			}
			after, err := f.store.Load()
			if err != nil || !reflect.DeepEqual(before.DSM, after.DSM) || tunnel.Status().Code != "" {
				t.Fatal("reconnect changed the approved endpoint or remained blocked", err, tunnel.Status())
			}
			private := provider.ApprovedPrivateTargets{Store: f.store, DSMPort: f.owner.cfg.DSMPort, EnsureDSM: f.owner.BindTrustedDSM}
			input := []provider.PortMapping{{Protocol: "https", LocalPort: f.dsm.port, PublicPort: 5443}}
			if _, err := private.ResolvePrivateTargets(ctx, input, "nas.example.ts.net"); err != nil {
				t.Fatal("private mapping failed", err)
			}
			review, err := f.api.InspectDSM(ctx, apps.DSMInspectRequest{Scope: apps.Public})
			if err != nil || review.DSM != nil {
				t.Fatal("unexpected certificate review", review, err)
			}
		})
	}
}

// Previous releases withdrew the public endpoint after a sustained mismatch.
// Restore uses the retained port and enabled domain without an administrator.
func TestUpgradeRestoresWithdrawnDomainWithLegacyPin(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, false)
	if err := f.store.Update(ctx, func(s *apps.State) error {
		s.DSM = &apps.DSMState{Port: f.dsm.port, Pin: apps.Pin{Mode: "S", SPKI: strings.Repeat("b", 64), CertSHA256: strings.Repeat("a", 64)}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tunnel, _, _ := realTunnel(t, f, true)
	if err := tunnel.Restore(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.owner.Lifecycle().Recover(ctx); err != nil {
		t.Fatal(err)
	}
	state, err := f.store.Load()
	if err != nil || state.DSM == nil || state.DSM.Public == nil || state.DSM.Private != nil || tunnel.Status().Code != "" {
		t.Fatal("upgrade did not restore just the configured domain", err, state.DSM, tunnel.Status())
	}
	if code, _, err := request(t, f.store.Dir, state.DSM.Public.Socket, state.DSM.Public.Authority); err != nil || code != 200 {
		t.Fatal("restored endpoint did not forward", code, err)
	}
}

func TestUnchangedDSMTrustRepairsWithdrawnEndpointWithoutReview(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, false)
	if err := f.owner.TrustDSMFirstUse(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.owner.BindTrustedDSM(ctx, apps.Public, "nas.example.com"); err != nil {
		t.Fatal(err)
	}
	state, _ := f.store.Load()
	binding := apps.PinBindings(state)[0]
	if err := (apps.StorePinState{Store: f.store}).Suspend(ctx, binding, "cert_mismatch", false); err != nil {
		t.Fatal(err)
	}
	review, err := f.api.InspectDSM(ctx, apps.DSMInspectRequest{Scope: apps.Public})
	if err != nil || review.DSM != nil {
		t.Fatal("unchanged cert asked for trust again", review, err)
	}
	if _, err = cloudflare.ApprovedDSMTarget(f.store, f.owner.cfg.DSMPort)(ctx, "nas.example.com"); err != nil {
		t.Fatal("valid trust stayed stuck", err)
	}
}

func TestQuickDSMUsesPinnedHTTPSAndOnlyCurrentAuthority(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, false)
	if err := f.owner.TrustDSMFirstUse(ctx); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"first.trycloudflare.com", "second.trycloudflare.com"} {
		if err := f.owner.BindTrustedDSM(ctx, apps.Public, host); err != nil {
			t.Fatal(err)
		}
		state, err := f.store.Load()
		if err != nil || state.DSM.Public.Socket != apps.QuickDSMSocketID {
			t.Fatal("unstable Quick socket", err)
		}
		if code, _, err := request(t, f.store.Dir, apps.QuickDSMSocketID, host); err != nil || code != 200 {
			t.Fatal("pinned HTTPS failed", code, err)
		}
		if code, _, err := request(t, f.store.Dir, apps.QuickDSMSocketID, "other.trycloudflare.com"); err == nil && code == 200 {
			t.Fatal("foreign authority forwarded")
		}
	}
	state, _ := f.store.Load()
	f.dsm.cert.Store(testCertificate(t))
	f.dsm.server.CloseClientConnections()
	if err := f.owner.BindTrustedDSM(ctx, apps.Public, "second.trycloudflare.com"); err != nil {
		t.Fatal("changed certificate rejected", err)
	}
	if code, _, err := request(t, f.store.Dir, apps.QuickDSMSocketID, "second.trycloudflare.com"); err != nil || code != 200 {
		t.Fatal("replacement certificate failed", code, err)
	}
	after, _ := f.store.Load()
	if !reflect.DeepEqual(state.DSM.Pin, after.DSM.Pin) {
		t.Fatal("background rebind changed trust")
	}
}
