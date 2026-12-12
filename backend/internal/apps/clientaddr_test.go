package apps

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"testing"
)

// forgedAddresses is what a client can put on any request by itself.
func forgedAddresses(h http.Header) {
	h.Set("Forwarded", "for=198.51.100.66")
	h.Set("X-Forwarded-For", "198.51.100.66")
	h.Set("X-Real-Ip", "198.51.100.66")
	h.Set("Cf-Connecting-Ip", "198.51.100.66")
	h.Set("True-Client-Ip", "198.51.100.66")
}

func TestRouteFor(t *testing.T) {
	for _, c := range []struct {
		listener, binding string
		want              clientRoute
	}{
		{"tailscale", "", routeTailscale},
		{"cloudflared", "", routeCloudflared},
		{"cloudflared", "cloudflare", routeCloudflared},
		{"cloudflared", Workers, routeNone},
		{"cloudflared", "netbird", routeNone},
		{"", "", routeNone},
	} {
		if got := routeFor(c.listener, c.binding); got != c.want {
			t.Errorf("routeFor(%q, %q) = %v, want %v", c.listener, c.binding, got, c.want)
		}
	}
}

func TestSetClientAddress(t *testing.T) {
	type header = map[string][]string
	for _, c := range []struct {
		name  string
		route clientRoute
		in    header
		want  string // "" means no address at all
	}{
		// cloudflared: Cloudflare's edge value wins over every forged copy.
		{"cloudflared edge value", routeCloudflared, header{"Cf-Connecting-Ip": {"203.0.113.7"}, "X-Forwarded-For": {"198.51.100.66, 203.0.113.7"}, "Forwarded": {"for=198.51.100.66"}, "True-Client-Ip": {"198.51.100.66"}, "X-Real-Ip": {"198.51.100.66"}}, "203.0.113.7"},
		{"cloudflared ipv6", routeCloudflared, header{"Cf-Connecting-Ip": {"2001:db8::7"}}, "2001:db8::7"},
		{"cloudflared mapped ipv4", routeCloudflared, header{"Cf-Connecting-Ip": {"::ffff:203.0.113.7"}}, "203.0.113.7"},
		{"cloudflared missing edge value", routeCloudflared, header{"X-Forwarded-For": {"198.51.100.66"}}, ""},
		{"cloudflared list", routeCloudflared, header{"Cf-Connecting-Ip": {"198.51.100.66, 203.0.113.7"}}, ""},
		{"cloudflared two values", routeCloudflared, header{"Cf-Connecting-Ip": {"198.51.100.66", "203.0.113.7"}}, ""},
		{"cloudflared garbage", routeCloudflared, header{"Cf-Connecting-Ip": {"nas.example.com"}}, ""},
		{"cloudflared zone", routeCloudflared, header{"Cf-Connecting-Ip": {"fe80::1%eth0"}}, ""},
		// Tailscale: tailscaled's peer address; a forged CF-Connecting-IP is ignored.
		{"tailscale peer", routeTailscale, header{"X-Forwarded-For": {"100.101.102.103"}, "Cf-Connecting-Ip": {"198.51.100.66"}, "Forwarded": {"for=198.51.100.66"}, "True-Client-Ip": {"198.51.100.66"}, "X-Real-Ip": {"198.51.100.66"}}, "100.101.102.103"},
		{"tailscale ipv6 peer", routeTailscale, header{"X-Forwarded-For": {"fd7a:115c:a1e0::1"}}, "fd7a:115c:a1e0::1"},
		{"tailscale spoofed cf only", routeTailscale, header{"Cf-Connecting-Ip": {"198.51.100.66"}}, ""},
		{"tailscale non-tailnet", routeTailscale, header{"X-Forwarded-For": {"198.51.100.66"}}, ""},
		{"tailscale chain", routeTailscale, header{"X-Forwarded-For": {"198.51.100.66, 100.101.102.103"}}, ""},
		// Workers relay and others: nothing is trusted, everything is dropped.
		{"other forged", routeNone, header{"Cf-Connecting-Ip": {"198.51.100.66"}, "X-Forwarded-For": {"100.101.102.103"}, "Forwarded": {"for=198.51.100.66"}, "True-Client-Ip": {"198.51.100.66"}, "X-Real-Ip": {"198.51.100.66"}}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := http.Header(c.in).Clone()
			out := in.Clone()
			out.Set("X-Keep", "1")
			setClientAddress(c.route, in, out)
			for _, h := range []string{"Forwarded", "Cf-Connecting-Ip", "True-Client-Ip"} {
				if v := out.Values(h); len(v) != 0 {
					t.Errorf("%s survived: %v", h, v)
				}
			}
			if c.want == "" {
				if v := out.Values("X-Forwarded-For"); len(v) != 0 {
					t.Errorf("X-Forwarded-For = %v, want none", v)
				}
				if v := out.Values("X-Real-Ip"); len(v) != 0 {
					t.Errorf("X-Real-Ip = %v, want none", v)
				}
			} else {
				if v := out.Values("X-Forwarded-For"); len(v) != 1 || v[0] != c.want {
					t.Errorf("X-Forwarded-For = %v, want %s", v, c.want)
				}
				if v := out.Values("X-Real-Ip"); len(v) != 1 || v[0] != c.want {
					t.Errorf("X-Real-Ip = %v, want %s", v, c.want)
				}
			}
			if out.Get("X-Keep") != "1" {
				t.Error("unrelated header lost")
			}
		})
	}
}

// End to end through a running pin proxy: what the App receives on each route.
func TestPinProxyForwardsVerifiedClientAddress(t *testing.T) {
	for _, c := range []struct {
		name, listener, binding string
		set                     map[string]string // the provider's own header, after the forged ones
		want                    string
	}{
		{"cloudflared", "cloudflared", "", map[string]string{"Cf-Connecting-Ip": "203.0.113.7"}, "203.0.113.7"},
		// Cloudflare's edge always sets CF-Connecting-IP; if it is ever missing,
		// the forged X-Forwarded-For and the rest must not stand in for it.
		{"cloudflared without edge value", "cloudflared", "", map[string]string{"Cf-Connecting-Ip": ""}, ""},
		{"tailscale", "tailscale", "", map[string]string{"X-Forwarded-For": "100.101.102.103"}, "100.101.102.103"},
		{"tailscale spoofed", "tailscale", "", nil, ""},
		{"workers", "cloudflared", Workers, map[string]string{"Cf-Connecting-Ip": "203.0.113.7"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newPinLab(t)
			b := l.binding()
			b.Provider = c.binding
			host := "localhost"
			if c.listener == "cloudflared" {
				b.Authority, host = "nas.example.com", "nas.example.com"
			}
			r := startPin(t, l, b, c.listener, nil)
			req, _ := http.NewRequest("GET", "http://localhost/", nil)
			req.Host = host
			forgedAddresses(req.Header)
			for k, v := range c.set {
				if v == "" {
					req.Header.Del(k)
					continue
				}
				req.Header.Set(k, v)
			}
			res, err := r.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(res.Body)
			res.Body.Close()
			var body map[string]any
			if res.StatusCode != 200 || json.Unmarshal(raw, &body) != nil {
				t.Fatalf("%d %s", res.StatusCode, raw)
			}
			checkAppSaw(t, body, c.want)
		})
	}
}

func checkAppSaw(t *testing.T, body map[string]any, want string) {
	t.Helper()
	for _, h := range []string{"forwarded", "cf_connecting_ip", "true_client_ip", "x_forwarded_host", "x_forwarded_proto"} {
		if v := body[h]; v != nil {
			t.Errorf("App saw %s: %v", h, v)
		}
	}
	for _, h := range []string{"x_forwarded_for", "x_real_ip"} {
		v, _ := body[h].([]any)
		if want == "" && body[h] != nil || want != "" && (len(v) != 1 || v[0] != want) {
			t.Errorf("App saw %s = %v, want %q", h, body[h], want)
		}
	}
}

// forwardDSM carries big uploads outside the ReverseProxy. Those requests are
// built by the upload code, partly from page JSON, so it trusts no header and
// takes the address only from the context ServeHTTP set.
func TestForwardDSMForwardsVerifiedClientAddress(t *testing.T) {
	for _, c := range []struct {
		name  string
		route clientRoute
		mark  bool // ServeHTTP ran withClientAddress on the caller's request
		want  string
	}{
		{"cloudflared", routeCloudflared, true, "203.0.113.7"},
		{"workers", routeNone, true, ""},
		{"headers only", routeCloudflared, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newPinLab(t)
			b := l.binding()
			b.Authority = "nas.example.com"
			r := startPin(t, l, b, "cloudflared", nil)
			target := &url.URL{Scheme: "https", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(b.Port))}
			caller, _ := http.NewRequest("POST", "http://nas.example.com/_connect/upload/sessions", nil)
			caller.Header.Set("Cf-Connecting-Ip", "203.0.113.7")
			ctx := context.Background()
			if c.mark {
				ctx = withClientAddress(caller, c.route).Context()
			}
			// The request the upload code builds: page headers, forged addresses included.
			req, _ := http.NewRequestWithContext(ctx, "GET", "http://nas.example.com/", nil)
			forgedAddresses(req.Header)
			req.Header.Set("Cf-Connecting-Ip", "198.51.100.66")
			res, err := r.p.forwardDSM(target)(req)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(res.Body)
			res.Body.Close()
			var body map[string]any
			if res.StatusCode != 200 || json.Unmarshal(raw, &body) != nil {
				t.Fatalf("%d %s", res.StatusCode, raw)
			}
			checkAppSaw(t, body, c.want)
			if req.Header.Get("Cf-Connecting-Ip") != "198.51.100.66" {
				t.Error("forwardDSM changed the caller's request")
			}
		})
	}
}

func TestCustomProxyForwardsVerifiedClientAddress(t *testing.T) {
	for _, c := range []struct {
		name, provider, want string
	}{{"cloudflared", "", "203.0.113.7"}, {"cloudflare", "cloudflare", "203.0.113.7"}, {"workers", Workers, ""}} {
		t.Run(c.name, func(t *testing.T) {
			l := newCustomLabProvider(t, c.provider, true, false, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
			h := http.Header{}
			forgedAddresses(h)
			h.Set("Cf-Connecting-Ip", "203.0.113.7")
			res := l.do("GET", "/", h, "")
			res.Body.Close()
			if res.StatusCode != 200 {
				t.Fatal(res.StatusCode)
			}
			r := <-l.seen
			for _, k := range []string{"Forwarded", "Cf-Connecting-Ip", "True-Client-Ip"} {
				if v := r.Header.Values(k); len(v) != 0 {
					t.Errorf("App saw %s: %v", k, v)
				}
			}
			for _, k := range []string{"X-Forwarded-For", "X-Real-Ip"} {
				v := r.Header.Values(k)
				if c.want == "" && len(v) != 0 || c.want != "" && (len(v) != 1 || v[0] != c.want) {
					t.Errorf("App saw %s = %v, want %q", k, v, c.want)
				}
			}
			if r.Header.Get("X-Forwarded-Host") != customAuthority || r.Header.Get("X-Forwarded-Proto") != "https" {
				t.Error("X-Forwarded-Host/Proto changed")
			}
		})
	}
}
