# Gluetun ServerSelect

A self-hosted server picker UI for one Gluetun instance. Uses Gluetun's control endpoint to change the server and connect/disconnect without recreating the container. Only lists servers available for the selected VPN provider.

You can use it wherever you use Gluetun. I have included an example on how to set up a **Tailscale exit node** container so your internet traffic can still go through a VPN when connected to your tailnet.

## Example: Tailscale exit node setup
1. Copy the env template and restrict access to it:
```sh
cp .env.example .env
chmod 600 .env
```
2. Generate API key for Gluetun's control endpoint:
```sh
docker run --rm qmcgaw/gluetun:3.41.4-rc2 genkey
```
3. Collect/generate your VPN credentials, which depends on your provider. Instructions in [Gluetun wiki](https://github.com/qdm12/gluetun-wiki/tree/main/setup/providers).
4. Add new Linux server in your Tailscale machines console. Note the auth key.
5. Enter values in your `.env` file, leaving any unneeded fields empty or default.
    - See `SECURITY.md` for authentication options for the web UI.
6. You can change the named volumes in `compose.yaml` and `compose.tailscale.yaml` to bind mounts if you wish. `catalog` must be a shared volume/folder between gluetun and serverselect.
7. Run `docker compose -f compose.yaml -f compose.tailscale.yaml up -d --build`. UI runs on port `8090`; mapping has to be changed in the compose file.
8. In Tailscale machines console, approve the new exit node. See [Tailscale's exit node guide](https://tailscale.com/docs/features/exit-nodes/configure).
9. In the Tailscale client device, enable the exit node. Check client public IP against server select UI. Check that disconnecting in the UI prevents the client from accessing the internet.
10. To stop the containers, use `docker-compose -f compose.yaml -f compose.tailscale.yaml down`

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

**Test latency** measures a TCP connection to port 443 from the UI container, outside the VPN. This reveals the host's outbound IP to the tested servers. Results expire after 15 minutes. A missing measurement can mean the port is closed. **Fastest** uses measured results in the filtered list. **Random** picks from all matching servers across every page, respecting the active tab, search, and location filters. Confirm the selected hostname before connecting.

A switch replaces location and hostname filters. The UI checks whether Gluetun applied the filters before retrying. If they match, it waits for startup without forcing another restart. A switch has two 30-second attempts followed, if necessary, by up to 60 seconds to restore the previous selection. If the VPN stays stopped across three consecutive checks during recovery, the UI requests a start without issuing a stop. A public IP timeout means the UI could not verify connectivity. Check Gluetun's startup health, DNS and public IP logs. If the connection remains unverified, select another server or use **Reconnect**. It remembers the last successful hostname and reapplies it when a running Gluetun has different settings. Avoid multiple controllers managing the same instance. A manually stopped VPN stays stopped until requested.

See [security and reverse proxy setup](SECURITY.md). This independent project is distributed under the [MIT license](LICENSE).

## Try just the UI

With [mise](https://mise.jdx.dev/) installed, review and trust the project configuration, then run

```sh
mise trust
mise install
mise run setup
mise run dev
```
