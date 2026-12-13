package cfaccess

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type jwtFixture struct {
	key    *rsa.PrivateKey
	claims map[string]any
}

func newJWTFixture(t *testing.T) (*Manager, jwtFixture) {
	t.Helper()
	m, _ := managerFixture(t)
	ctx := context.Background()
	if _, e := m.Apply(ctx, Request{Emails: []string{"reader@example.test"}}); e != nil {
		t.Fatal(e)
	}
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	claims := map[string]any{"iss": "https://fixture.cloudflareaccess.com", "aud": []string{"aud-1"}, "email": "reader@example.test", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "type": "app"}
	return m, jwtFixture{key: key, claims: claims}
}

func (f jwtFixture) jwk(kid string) map[string]string {
	key := f.key
	return map[string]string{"kid": kid, "kty": "RSA", "alg": "RS256", "use": "sig", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}
}

func (f jwtFixture) token(kid string) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid})
	b, _ := json.Marshal(f.claims)
	raw := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	return raw + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestOriginJWTRefusesMissingForgedWrongAudienceRemovedAndUnknownKey(t *testing.T) {
	m, fixture := newJWTFixture(t)
	ctx := context.Background()
	claims, token := fixture.claims, fixture.token
	var fetched atomic.Int32
	keys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetched.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"keys": []any{fixture.jwk("test-key")}})
	}))
	defer keys.Close()
	// Test transport maps the fixed trusted issuer URL onto a local fixture.
	m.keys.http = &http.Client{Transport: rewriteTransport{base: keys.URL}}
	good := token("test-key")
	if e := m.Verify(ctx, "web.example.test", good); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{"", good + "a", strings.Replace(good, ".", ".x", 1), token("unknown")} {
		if m.Verify(ctx, "web.example.test", bad) == nil {
			t.Fatal("accepted bad JWT")
		}
	}
	if n := fetched.Load(); n != 1 {
		t.Fatalf("got %d JWKS requests for a fresh set, want 1", n)
	}
	if m.Verify(ctx, "other.example.test", good) == nil {
		t.Fatal("accepted unknown hostname")
	}
	for name, value := range map[string]any{"iss": "https://attacker.invalid", "aud": []string{"other"}, "email": "removed@example.test", "exp": time.Now().Add(-time.Second).Unix(), "nbf": time.Now().Add(time.Hour).Unix(), "type": "service_token"} {
		old, exists := claims[name]
		claims[name] = value
		if m.Verify(ctx, "web.example.test", token("test-key")) == nil {
			t.Fatal("accepted wrong " + name)
		}
		if exists {
			claims[name] = old
		} else {
			delete(claims, name)
		}
	}
	m.state.Synced = false
	m.publish()
	if m.Verify(ctx, "web.example.test", good) == nil {
		t.Fatal("pending revision accepted")
	}
}

// Signal when the second verifier is selecting on its context and the shared result.
type waitContext struct {
	context.Context
	waiting func()
}

func (c waitContext) Done() <-chan struct{} {
	c.waiting()
	return c.Context.Done()
}

func TestOriginJWTSharedRefreshDoesNotBlockCachedVerification(t *testing.T) {
	m, fixture := newJWTFixture(t)
	m.keys.issuer = m.view.Load().Issuer
	m.keys.checked = time.Now().Add(-time.Minute)
	m.keys.keys = map[string]*rsa.PublicKey{"cached": &fixture.key.PublicKey}

	var requests atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			close(started)
		}
		<-release
		json.NewEncoder(w).Encode(map[string]any{"keys": []any{fixture.jwk("rotated")}})
	}))
	defer server.Close()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	m.keys.http = &http.Client{Transport: rewriteTransport{base: server.URL}}

	verify := func(ctx context.Context, kid string) <-chan error {
		token := fixture.token(kid)
		done := make(chan error, 1)
		go func() { done <- m.Verify(ctx, "web.example.test", token) }()
		return done
	}
	first := verify(t.Context(), "rotated")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("refresh did not start")
	}
	select {
	case err := <-verify(t.Context(), "cached"):
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cached verification blocked on the refresh")
	}
	waiting := make(chan struct{})
	second := verify(waitContext{t.Context(), sync.OnceFunc(func() { close(waiting) })}, "unknown")
	select {
	case <-waiting:
	case <-time.After(2 * time.Second):
		t.Fatal("second verifier did not join the refresh")
	}
	unblock()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; Code(err) != "access_jwt_invalid" {
		t.Fatalf("unknown kid got %q, want access_jwt_invalid", Code(err))
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("got %d JWKS requests, want 1", n)
	}
}

func TestOriginJWTFailedRefreshPreservesKeyUntilExpiry(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	const issuer = "https://fixture.cloudflareaccess.com"
	key := &rsa.PublicKey{}
	cache := keyCache{
		issuer: issuer, checked: time.Now().Add(-time.Minute),
		keys: map[string]*rsa.PublicKey{"cached": key},
		http: &http.Client{Transport: rewriteTransport{base: server.URL}},
	}
	for _, kid := range []string{"unknown", "another"} {
		if _, err := cache.key(t.Context(), issuer, kid); Code(err) != "access_jwt_unavailable" {
			t.Fatalf("kid %q got %q, want access_jwt_unavailable", kid, Code(err))
		}
	}
	if got, err := cache.key(t.Context(), issuer, "cached"); err != nil || got != key {
		t.Fatal("lost valid cached key after failed refresh")
	}
	cache.checked = time.Now().Add(-6 * time.Minute)
	if _, err := cache.key(t.Context(), issuer, "cached"); Code(err) != "access_jwt_unavailable" {
		t.Fatal("expected expired key to fail during retry cooldown")
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("got %d JWKS requests during retry cooldown, want 1", n)
	}
}

type rewriteTransport struct{ base string }

func (r rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	u := *req.URL
	clone.URL = &u
	parts := strings.SplitN(r.base, "://", 2)
	u.Scheme = parts[0]
	u.Host = parts[1]
	return http.DefaultTransport.RoundTrip(clone)
}
func TestUnusedOriginDoesNotFetchOrRequireJWT(t *testing.T) {
	m, _ := managerFixture(t)
	if e := m.Verify(context.Background(), "web.example.test", ""); e != nil {
		t.Fatal(e)
	}
}
