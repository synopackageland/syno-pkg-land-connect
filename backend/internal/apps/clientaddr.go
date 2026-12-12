package apps

import (
	"context"
	"net/http"
	"net/netip"
)

// clientAddressHeaders are every header an App or DSM may read as the client
// address. A browser can send any of them, so each proxy path drops all of
// them and then sets only the address Connect itself verified.
var clientAddressHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip"}

// Tailscale assigns node addresses only from these ranges.
var tailnetPrefixes = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd7a:115c:a1e0::/48")}

// Route names the path a request took to the proxy socket. Only the provider
// daemon of that route can connect to a scope's private socket, so the route
// says which header, if any, the provider itself wrote.
type clientRoute int

const (
	// routeNone: no verified source (Workers relay, unknown providers).
	routeNone clientRoute = iota
	// routeCloudflared: Cloudflare's edge sets CF-Connecting-IP, replacing a
	// client's copy, and cloudflared carries it over the tunnel.
	routeCloudflared
	// routeTailscale: tailscaled's Serve proxy sets X-Forwarded-For to the
	// tailnet peer address, replacing a client's copy (ipn/ipnlocal/serve.go,
	// addProxyForwardedHeaders).
	routeTailscale
)

// routeFor maps a pin proxy's listener provider and its binding's provider to
// a route. A public scope served by the Workers relay still runs behind a
// "cloudflared" pin proxy, so the binding's own provider decides.
func routeFor(listener, binding string) clientRoute {
	switch {
	case listener == "tailscale":
		return routeTailscale
	case listener == "cloudflared" && (binding == "" || binding == "cloudflare"):
		return routeCloudflared
	}
	return routeNone
}

// verifiedClient reads the client address the route's provider set on in.
// It must run before the copy is stripped. Anything other than exactly one
// well-formed address yields no address.
func verifiedClient(route clientRoute, in http.Header) (netip.Addr, bool) {
	var name string
	switch route {
	case routeCloudflared:
		name = "Cf-Connecting-Ip"
	case routeTailscale:
		name = "X-Forwarded-For"
	default:
		return netip.Addr{}, false
	}
	values := in.Values(name)
	if len(values) != 1 {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(values[0])
	if err != nil || addr.Zone() != "" {
		return netip.Addr{}, false
	}
	addr = addr.Unmap()
	if route == routeTailscale && !inTailnet(addr) {
		return netip.Addr{}, false
	}
	return addr, true
}

func inTailnet(a netip.Addr) bool {
	for _, p := range tailnetPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// setClientAddress strips every client address header from out and, when the
// route has a verified address in in, sets X-Forwarded-For and X-Real-Ip to it.
// in and out may be the same header map.
func setClientAddress(route clientRoute, in, out http.Header) {
	addr, ok := verifiedClient(route, in)
	for _, h := range clientAddressHeaders {
		out.Del(h)
	}
	if ok {
		out.Set("X-Forwarded-For", addr.String())
		out.Set("X-Real-Ip", addr.String())
	}
}

type clientAddressKey struct{}

// withClientAddress records the route's verified address on a request that
// Connect hands to code building its own DSM requests (large uploads). Those
// requests carry headers from the page, so their forwarder reads the address
// only from here, never from a header.
func withClientAddress(r *http.Request, route clientRoute) *http.Request {
	if addr, ok := verifiedClient(route, r.Header); ok {
		return r.WithContext(context.WithValue(r.Context(), clientAddressKey{}, addr))
	}
	return r
}

// setContextClientAddress strips every client address header from out and
// sets the address withClientAddress recorded on ctx, if any.
func setContextClientAddress(ctx context.Context, out http.Header) {
	for _, h := range clientAddressHeaders {
		out.Del(h)
	}
	if addr, ok := ctx.Value(clientAddressKey{}).(netip.Addr); ok && addr.IsValid() {
		out.Set("X-Forwarded-For", addr.String())
		out.Set("X-Real-Ip", addr.String())
	}
}
