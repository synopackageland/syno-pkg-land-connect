# Client address for Apps

Connect tells DSM and Apps the address of the browser behind a request, but
only when the route that carried the request verified that address itself. Connect
never takes an address from a header the browser could set.

## What Connect sends

Every App-facing proxy path removes `Forwarded`, `X-Forwarded-For`,
`X-Real-Ip`, `CF-Connecting-IP` and `True-Client-Ip` from the request.
It then sets `X-Forwarded-For` and `X-Real-Ip` to one verified address, or
sends neither. These paths are the pin proxy (Apps and DSM), its large-upload
forwarder, the custom App proxy and the Workers relay client.

| Route | Verified source | Sent to DSM or the App |
| --- | --- | --- |
| Cloudflare tunnel (cloudflared) | `CF-Connecting-IP`. Cloudflare's edge sets it and replaces any copy from the client. Connect reads it only on a scope served by cloudflared. | `X-Forwarded-For: <client>`, `X-Real-Ip: <client>` |
| Tailscale | `X-Forwarded-For` from tailscaled's Serve proxy. It holds the tailnet peer's address and replaces any copy from the client (tailscale `ipn/ipnlocal/serve.go`, `addProxyForwardedHeaders`). Connect accepts only one address inside 100.64.0.0/10 or fd7a:115c:a1e0::/48. | `X-Forwarded-For: <peer>`, `X-Real-Ip: <peer>` |
| Workers relay (workers.dev) | None. The relay protocol carries no verified address. | Neither header |

A proxy socket lives in Connect's private `var/run`, and only the provider
daemon of that scope connects to it. The route is fixed by the binding:
Connect never chooses it from the request. If the expected header is missing,
repeated, a list or not one IP address, Connect sends no address.
`X-Forwarded-Host` and `X-Forwarded-Proto` behave as before.

## What an App sees behind DSM's nginx

Apps that DSM's nginx serves (port 5000/5001, `/synopkgland/<package>/`,
and the App Portal) are reached through nginx. Connect connects to nginx from
`127.0.0.1`. The stock DSM nginx template (`/usr/syno/share/nginx/nginx.mustache`)
sets these at the http level:

```nginx
real_ip_header    X-Forwarded-For;
real_ip_recursive on;
set_real_ip_from  127.0.0.1;
```

Each package location then sets `proxy_set_header X-Real-IP $remote_addr;`.
nginx does not append to `X-Forwarded-For`; a location without its own rule
passes the header on unchanged.

| Request | `X-Real-IP` the App receives | `X-Forwarded-For` the App receives |
| --- | --- | --- |
| Browser through Connect's Cloudflare tunnel | the browser's address | the browser's address |
| Tailscale peer through Connect | the tailnet peer's address | the tailnet peer's address |
| Through the Workers relay | `127.0.0.1` | none |
| LAN browser sending a forged `X-Forwarded-For` | the LAN browser's own address | the forged value, unchanged |

## What an App should verify

- Read the client address from `X-Real-IP` only. nginx always overwrites it
  with the address it verified.
- Never read `X-Forwarded-For`, `Forwarded`, `CF-Connecting-IP` or
  `True-Client-IP`. Behind nginx, a LAN client can set them to anything.
- Treat `127.0.0.1` or `::1` in `X-Real-IP` as "no verified address": for
  example, the Workers relay, or a local process.
- An App that Connect serves directly (its own HTTPS port, not nginx, or a
  custom App) receives Connect's `X-Forwarded-For`/`X-Real-Ip` as the only
  value. It may use them only when the App listens on loopback alone, because a
  LAN client that reaches the port directly could send the same headers.

## Remaining risk

nginx trusts `X-Forwarded-For` from every connection that comes from
`127.0.0.1`, not only from Connect. Any other process on the NAS that connects to
nginx over loopback can set the address an App sees. That is DSM's own
default, and it holds without Connect too. Docker containers on a bridge
network reach nginx from their bridge address, not loopback, so this does not
apply to them; a container on the host network does count as a local process.

DSM ties a sign-in session to the client address. Sessions opened through
Connect are now tied to the browser's real address, not `127.0.0.1`. A
session started before this change ends once after the upgrade. A session also
ends when the browser's address changes, as it does when someone signs in to
DSM directly.
