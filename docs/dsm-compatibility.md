# DSM compatibility

Connect ships one SPK per CPU (x86_64, aarch64, armv7) starting at DSM 7.1.1-42962. Mobile is a separate, optional package starting at DSM 7.2-64570. Both are ordinary unsigned CLI-built packages running as their own package accounts.

## Installation and upgrade

The old Connect manifest set a 7.2 floor and used `ui.short_paths` to declare an nginx location for `/m`. The CLI places this in the SPK's `conf/resource` as `web-config.nginx-static-config`. DSM 7.1.1 rejects such unsigned SPKs with Package Center error 320 before lifecycle scripts run. Synology documents Web Config for third-party packages starting with DSM 7.2. The pinned CLI records the unsigned-package rejection and the separate executor path for packages using its Application Portal feature. Connect declares no Application Portal alias, executor or root operation. Its mobile launcher metadata alone produces no Web Config resource. [Synology Web Config](https://help.synology.com/developer-guide/resource_acquisition/web_config.html) · [CLI 0.54.8 portal reference](https://unpkg.com/@synopackageland/cli@0.54.8/skills/reference/portal.md)

Upgrade Connect before installing Mobile. Mobile checks the previous Connect package's installed nginx fragment before installation, including when Connect is stopped. Connect's replacement SPK contains neither the old stable page nor the nginx registration. Mobile supplies the only registration, its own stable page and a new PWA scope. Users of the old Home Screen icon should remove it, open Mobile's `/m`, and add it to the Home Screen again. Previously saved NAS entries may need to be added again. There is no migration of browser storage or change to Connect's saved connection settings.

Mobile's DSM window reads its own administrator status first. It can show the current DSM address and instructions without Connect. An installed Connect can supply additional addresses using its existing session-scoped CGI. On Connect's overview, `app.status` reports whether DSM admits the Mobile installer and whether its stable pointer exists. The only OS check reads DSM's local `/etc.defaults/VERSION`.

## WebAPI evidence

The public API discovery interface reports the range supported by the particular DSM installation. The historical API.Info response below predates DSM 7.2 general availability, but does not identify its precise build or model. Treat the ranges as discovery evidence and verify each required method on the target build. Method names in this table are the ones used by Connect, not methods enumerated by API.Info. [Synology discovery and error codes](https://kb.synology.com/en-global/DG/DSM_Login_Web_API_Guide/2) · [February 2023 API.Info response](https://gist.github.com/synfinner/f23ee1764191ed1b40d49272358ea696)

| Consumer | DSM API and requested version | Historical advertised range and runtime behavior |
| --- | --- | --- |
| Add App from Login Portal | SYNO.Core.AppPortal list v2, SYNO.Core.Desktop.Initdata get v1 | AppPortal 1–2, Initdata 1. On 7.1.1 query SYNO.API.Info v1 for the portal's range. An absent API or a missing method/version (102–104) hides those suggestions and explains why. Other candidates and manual URLs remain available. Disabled factory ports are never used. A missing icon lookup only drops the icon. 7.2+ retains the original direct v2 request and retry behavior |
| DSM services and ports | SYNO.Core.Service.PortInfo load v1 | 1. Used for display names. The backend also reads DSM and package service definitions. The pinned SDK sends the token in the header. Its tests record the token behavior on both 7.1.1 and 7.4.1 |
| Connection overview | SYNO.Core.QuickConnect get v2/status v1, SYNO.Core.DDNS.Record list v1, SYNO.Core.Web.DSM get v2, SYNO.Core.Web.DSM.External get v1 | QuickConnect 1–3, DDNS.Record 1, Web.DSM 1–2, Web.DSM.External 1. Only configured entries returned by DSM appear. The existing readers handle absent optional fields |
| External address settings | SYNO.Core.Web.DSM.External get/set v1 | 1. The administrator can edit the values after a successful read in their session |
| Provider checks and custom App sign-in | SYNO.API.Info query v1, SYNO.API.Auth login/logout v7 | Info 1, Auth 1–7. The existing login gate retains its version, DSM session, MFA and refusal behavior |
| Security indicators | SYNO.Core.Security.AutoBlock and SYNO.Core.OTP.EnforcePolicy get v1 | Both 1. Denied or absent reads give an unknown status |
| Browser uploads | SYNO.Core.Desktop.Timeout check v1, forwarded File Station upload | Timeout 1, SYNO.FileStation.Upload 2–3. Connect checks the session and forwards the browser's upload. App-specific handlers and package versions still require acceptance |

App URLs use Connect's own proxy and approval records. Connect does not provision reverse proxies, certificates, Web Station virtual hosts or Login Portal aliases through DSM administration APIs. Web Station service names or ports can appear as read-only suggestions. The backend's DSM port resolver has fixtures for both 7.1.1 and 7.4. No SDK release or downstream dependency change is required. [App URL implementation](../backend/internal/apps/README.md) · [DSM port fixtures](../backend/internal/ports/datastore_detector_test.go) · [SDK port transport](https://github.com/synopackageland/syno-pkg-land-sdk/blob/v0.53.52/ts/src/dsm/service-ports.ts)

## Device acceptance

- On DSM 7.1.1-42962, install the matching Connect SPK, start, stop, restart and upgrade with saved connections. Confirm the unsigned package is accepted, Mobile states its 7.2 requirement and the overview offers no Mobile launch or install action. Include the older armv7/kernel 3.10 model.
- On 7.1.1 and 7.2+, record the DSM build, model, relevant package versions and the discovery ranges above. Exercise administrator, expired-session and nonadministrator handling. Check native app alias/default path and saved port, detected services, manually added URL, enabling and reopening an approved App URL. Verify real responses for configured and unconfigured QuickConnect, DDNS, external settings, authentication/MFA and the security indicators.
- On both releases, exercise the existing providers and browser uploads using authorized test connections. Verify existing Connect settings and approvals survive upgrade and that DSM's own proxy and portal definitions are intact.
- On DSM 7.2+, try installing Mobile while an old Connect owns the route, upgrade Connect, then install Mobile. Test both packages independently and together, restart and uninstall each in either order. Check `/m`, `/m/`, the removed old Connect long URL, Mobile's stable URL, the QR code, and the DSM window with and without Connect.
- On iOS Safari and Android Chrome, start with the old saved icon and NAS list. Follow the upgrade message, remove the old icon, reopen `/m`, reinstall to the Home Screen, and add a NAS if necessary. Verify standalone launch, sign-in, a second NAS, LAN switching when Connect is available, and launch after another Mobile update.

All NAS and phone checks above are pending hardware acceptance. Offline fixtures and CLI inspect verify package contents and application behavior independently of Package Center's live install transaction.
