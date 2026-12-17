# Security and access

All authenticated visitors can control the same VPN and see the same history. Gluetun control endpoint itself is kept private, and only the UI exposed. The UI sends its gluetun API key from the backend.

## Access mode

- **basic** requires the username `admin` and a strong password set in `.env`.
- **forward** requires a trusted immediate proxy address and a nonempty `X-Forwarded-User` header. Limit `TRUSTED_PROXIES` to the proxy's exact address, such as `172.28.0.10/32`. Block direct access and overwrite the client-supplied identity header. The proxy must perform forward authentication.
- **none** permits control by anyone who can reach the service.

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

The example uses Compose variable substitution. If using Docker secrets instead, mount the secret files only into the services that need them and point the UI's `UI_PASSWORD_FILE` and `GLUETUN_API_KEY_FILE` at those paths. Provide a matching private control config to Gluetun. File values take precedence.

Data volume contains favorites, recent hostnames, measurements, and up to 100 activity entries. The Tailscale volume (if using the Tailscale exit node example) contains a device identity.

The project Codex profile in `.codex/config.toml` denies sandbox reads of `.env`, files ending in `.env`, and common local environment variants. The template `.env.example` remains readable.
