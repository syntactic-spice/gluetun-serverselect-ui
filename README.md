# Gluetun ServerSelect UI

A self-hosted server picker for one Gluetun instance. Search by location or hostname, save favorites, compare TCP latency, and switch the VPN without recreating the container. The responsive dashboard includes light and dark Gruvbox themes, recent selections, and connection activity.

## Try it without VPN credentials

With [mise](https://mise.jdx.dev/) installed, review and trust the project configuration, then run

```sh
mise trust
mise install
mise run setup
mise run dev
```

Open the local URL printed by Vite (normally http://127.0.0.1:5173). The **Demo** badge indicates a simulated Windscribe tunnel and synthetic measurements. The demo uses separate state in `data/mock`.

## Run with Windscribe Pro

Use a Linux host with Docker Engine, Compose 2.23.1 or newer, and `/dev/net/tun`. The [base Compose file](compose.yaml) builds the UI locally and pins the Gluetun 3.41.4-rc2 release candidate by digest. It contains [the fix for cancelled startup checks triggering repeated restarts](https://github.com/qdm12/gluetun/pull/3485), which is missing from v3.41.3. Only the WebUI port is published, on loopback by default.

1. Copy the template with `cp -n .env.example .env` and run `chmod 600 .env`.
2. Run `docker run --rm qmcgaw/gluetun:3.41.4-rc2 genkey`. Set `GLUETUN_API_KEY` to the result and set a separate strong `UI_PASSWORD`.
3. Enter the private key, preshared key and interface address from a generated [Windscribe WireGuard configuration](https://windscribe.com/getconfig/wireguard). For OpenVPN set `VPN_TYPE=openvpn` and enter the [generated OpenVPN username and password](https://windscribe.com/getconfig/openvpn). Leave unused fields blank.
4. Run `mise run docker:up` or `docker compose up -d --build`. Open http://127.0.0.1:8090 and sign in as **admin**. From a different machine use an SSH tunnel or an HTTPS reverse proxy.
5. Choose a row, click **Connect**, and confirm the hostname. Verify the tunnel reports a public IP. Use **Activity** for failures and recovery attempts. Stop the stack with `mise run docker:down`.

**Upgrading from v3.41.3** — Run `docker compose up -d --build` with the same Compose files used to start the stack. This recreates Gluetun and briefly interrupts VPN traffic. Rebuilding only the UI leaves the old restart behavior in place. If you use the Tailscale override, use `mise run docker:exit` from a connection independent of that exit node.

For another provider, change the Gluetun service according to its [provider setup instructions](https://github.com/qdm12/gluetun-wiki/tree/main/setup/providers). The UI discovers the active provider and protocol. It only lists catalog entries with a selectable hostname for that protocol. Provider account restrictions can still prevent a connection. Custom configurations without a catalog are unsupported.

## Tailscale exit node

The [Tailscale override](compose.tailscale.yaml) runs Tailscale in Gluetun's network namespace. Its userspace network stack opens outbound connections through Gluetun. The WebUI stays on the host's loopback address and remains accessible locally while the tunnel reconnects.

1. Create a Tailscale auth key for this device and set `TS_AUTHKEY` in the private environment file. Optionally set `TS_HOSTNAME`.
2. Run `mise run docker:exit` or `docker compose -f compose.yaml -f compose.tailscale.yaml up -d --build`.
3. In the Tailscale admin console, approve **Use as exit node** for `gluetun-exit`. Restrict exit-node use to intended users in your tailnet policy. Select the node on a test client. See [Tailscale's exit node guide](https://tailscale.com/docs/features/exit-nodes/configure).
4. Compare the client's public IPv4 address with the dashboard. Check DNS and IPv6 separately. Disconnect the VPN from the local UI and verify the test client cannot reach the internet via the host's ordinary address. Reconnect and repeat after a switch before relying on the setup.
5. Stop both services with `docker compose -f compose.yaml -f compose.tailscale.yaml down`. The Tailscale identity remains in its named volume.

[Userspace routing](https://tailscale.com/docs/reference/kernel-vs-userspace-routers) supports TCP and UDP with limited ICMP support. Tailscale starts after Gluetun is healthy. Switching interrupts active flows and may temporarily disconnect the exit node. Keep a management path independent of that node.

## Existing Gluetun installation

Attach the UI to the same private Docker network. Configure the eight routes listed in [compose.yaml](compose.yaml) in Gluetun's [control server](https://github.com/qdm12/gluetun-wiki/blob/main/setup/advanced/control-server.md). Keep public IP collection enabled. Share the catalog read-only and give UID 65532 write access to the UI's separate data directory. The UI needs no Docker socket or VPN keys.

| Setting | Default or purpose |
| --- | --- |
| `GLUETUN_URL` | `http://gluetun:8000`, without `/v1` |
| `GLUETUN_API_KEY` | Required outside mock mode. The UI also accepts `GLUETUN_API_KEY_FILE`. |
| `AUTH_MODE` | `basic`, `forward`, or `none` |
| `UI_PASSWORD` | Required for basic auth. Use `UI_PASSWORD_FILE` for a Docker secret. |
| `TRUSTED_PROXIES` | Comma-separated proxy CIDRs required in forward mode |
| `SERVERS_PATH` | `/gluetun`, containing `servers.json` or `servers/<provider>.json` |
| `DATA_DIR` | `/data` in the image. State is saved atomically to `state.json`. |
| `PROBE_CONCURRENCY` | 6 simultaneous connections, configurable from 1 through 32 |
| `LISTEN_ADDR` | `:8090` inside the container |
| `MOCK` | `false`. Enable only for an isolated demo. |

The UI polls Gluetun every five seconds and streams changes to the browser. Health means the VPN is running and reports a public IP. Uptime starts when the UI observes the connection. An initial automatic selection may have no known hostname. The displayed location comes from the public IP when available.

The UI reads the local catalog every minute. **Refresh** triggers Gluetun's updater. The Compose example also enables updates every 480 hours. If the local list is missing, a bundled [23-provider snapshot](https://github.com/qdm12/gluetun-servers/tree/d0e152239e9a28a1456e07f1fde09c8dfab8e7d9/pkg/servers) is used under its [MIT license](internal/catalog/LICENSE.servers). The snapshot can differ from Gluetun's current data.

**Test latency** measures a TCP connection to port 443 from the UI container, outside the VPN. This reveals the host's outbound IP to the tested servers. Results expire after 15 minutes. A missing measurement can mean the port is closed. **Fastest** uses measured results in the filtered list. **Random** uses the selected location filters.

A switch replaces location and hostname filters. The UI checks whether Gluetun applied the filters before retrying. If they match, it waits for startup without forcing another restart. A switch has two 30-second attempts followed, if necessary, by up to 60 seconds to restore the previous selection. If the VPN stays stopped across three consecutive checks during recovery, the UI requests a start without issuing a stop. A public IP timeout means the UI could not verify connectivity. Check Gluetun's startup health, DNS and public IP logs. If the connection remains unverified, select another server or use **Reconnect**. It remembers the last successful hostname and reapplies it when a running Gluetun has different settings. Avoid multiple controllers managing the same instance. A manually stopped VPN stays stopped until requested.

See [security and reverse proxy setup](SECURITY.md). This independent project is distributed under the [MIT license](LICENSE).
