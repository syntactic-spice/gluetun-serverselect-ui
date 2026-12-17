# Security and access

All authenticated visitors can control the same VPN and see the same history. Keep the control API private. Its settings endpoint may return VPN credentials. The UI exposes only selected status fields and sends its API key from the backend. Never share raw settings, environment files, Compose output containing interpolated secrets, or authentication headers.

## Choose an access mode

- **basic** requires the username `admin` and a strong password. Use HTTPS when crossing a network. The default loopback binding also works through an SSH tunnel.
- **forward** requires a trusted immediate proxy address and a nonempty `X-Forwarded-User` header. Limit `TRUSTED_PROXIES` to the proxy's exact address, such as `172.28.0.10/32`. Block direct access and overwrite the client-supplied identity header. The proxy must authenticate each request.
- **none** permits full control by anyone who can reach the service. Use only on isolated networks with other access controls.

For a Caddy proxy on the same Docker network, remove the UI's published port and route to its service name. With built-in basic authentication, a minimal Caddyfile is

```caddyfile
vpn.example.org {
    reverse_proxy serverselect:8090
}
```

For forward authentication with an existing Authelia instance, configure its access policy for this hostname, give Caddy a fixed private address, and set the UI to forward mode. Keep the original Host header and allow streaming responses.

```caddyfile
vpn.example.org {
    route {
        request_header -X-Forwarded-User
        request_header -Remote-User
        forward_auth authelia:9091 {
            uri /api/authz/forward-auth
            copy_headers Remote-User
        }
        reverse_proxy serverselect:8090 {
            header_up X-Forwarded-User {http.request.header.Remote-User}
        }
    }
}
```

Check that signed-out requests are challenged and that a forged identity from an untrusted peer returns 401. Never grant trust to an entire shared Docker network.

## Secrets and state

The example uses Compose variable substitution. For Docker secrets, mount the secret files only into the services that need them and point the UI's `UI_PASSWORD_FILE` and `GLUETUN_API_KEY_FILE` at those paths. Provide a matching private control config to Gluetun. File values take precedence. Protect the data volume, which contains favorites, recent hostnames, measurements, and up to 100 activity entries. The Tailscale volume contains a device identity.

The project Codex profile in `.codex/config.toml` denies sandbox reads of `.env`, files ending in `.env`, and common local environment variants. The template `.env.example` remains readable. Use a trusted project with the profile active. Managed settings may override it. Glob expansion is limited to 32 levels and may occur at process startup. Keep credentials out of source control regardless of the profile.

## Reporting

Report security issues privately to the repository owner. Include affected versions, reproduction steps, and redacted diagnostics.
