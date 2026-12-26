# RetroNet

A macOS menu bar app for reading selected public web pages from a legacy HTTP browser. RetroNet starts with a local portal and an empty approval list. It is **not a firewall, a VPN or a general Internet connection**.

## Build

With macOS 13 or later, Go 1.26 or later and Xcode Command Line Tools installed:

```sh
make test
make app
open build/RetroNet.app
```

The app is ad hoc signed for local development, not notarized. It runs only when opened. It does not install a system service or change network settings. The Go gateway tests also run separately with `go test -race ./internal/gateway`.

## Use

1. Isolate the guest first. Keep its direct networking disabled. Use a separate host policy that permits only the proxy endpoint. A browser setting alone does not contain other programs.
2. Launch RetroNet. **LAN** means only the local portal is available. Set the browser's HTTP proxy to `127.0.0.1`, port `18998`, without a bypass list. This assumes the guest can reach host loopback, as with a host-backed socket provider. It is not a physical LAN listener.
3. Open `http://retronet.test/` through the proxy. `http://neo98.test/` is an alias. The portal has no administrative controls.
4. In the Mac menu, choose **Approve Page…** and enter an exact public HTTPS page URL, such as `https://example.org/`. Use simple ASCII paths. Do not enter secrets, account links, private resources or URLs that perform actions. Approving a page does not fetch it.
5. Choose **Connect Web Reader**, refresh the portal and select a page. Only the local browser-to-proxy hop uses HTTP. RetroNet requests the stored HTTPS URL and returns escaped text in a small new HTML document. The original page's links, images, forms, styles and scripts are not forwarded.
6. **Disconnect Web Reader** cancels active reads and leaves the portal available. **Disconnect & Clear Pages** also forgets the approvals. **Quit RetroNet** closes the listener. The next launch starts empty.

If the port is busy, RetroNet does not choose another port. Do not combine it with another proxy on the same port. Verify which process owns the endpoint before using it.

## Trust boundaries

- Treat the guest as untrusted. Loopback is not client authentication. Any local process that can reach the listener can read the connected portal and request approved pages. Another process could bind the port after shutdown. This project cannot prevent the guest from reaching other services on its own.
- Only absolute-form HTTP GET and HEAD are accepted. HEAD returns local status without fetching. No CONNECT, arbitrary TCP, request bodies, wildcard approvals, query strings, redirects or guest-supplied credentials are forwarded. A new outbound request is built from a stored page address, not from guest headers.
- The reader uses IPv4, checks the DNS answer set against private, special and directly attached networks, pins a validated address and verifies TLS against the approved hostname. These checks cannot predict every network route. Use independent egress controls. The destination sees the gateway's public address, and DNS lookups use the host resolver.
- Only successful uncompressed UTF-8 HTML or plain text up to 1 MiB is accepted. Responses are translated to text, not rendered in a modern browser. Text can still be misleading or harmful; obsolete browsers remain risky. Never sign in or transmit sensitive information.
- Up to 32 approvals are kept in memory, with eight simultaneous client connections and at most one new upstream request per second. No request log or persistent allowlist is maintained by the app.

## Scope

This is an early web-reader prototype, not a replacement for host isolation. It has no file sharing, modem, PPP, IRC, streaming or archive service. No guest patch, operating system image, firmware or game is included. The tests use synthetic content and do not fetch public web pages.
