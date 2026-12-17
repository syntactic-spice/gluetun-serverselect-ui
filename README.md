# Gluetun ServerSelect

A self-hosted server picker UI for one Gluetun instance. Uses Gluetun's control endpoint to change the server and connect/disconnect without recreating the container. Only lists servers available for the selected VPN provider.

## Choose a Compose stack

| File | Services | ServerSelect image |
| --- | --- | --- |
| [tailscale-compose/compose.yaml](tailscale-compose/compose.yaml) | Gluetun, ServerSelect and a Tailscale exit node | Prebuilt image |
| [compose.dev.yaml](compose.dev.yaml) | Gluetun and ServerSelect | Built from the checkout |

Run one file at a time. Both use host port 8090. The development stack uses a separate Compose project and data volumes. Run the commands below from the repository root. The exit-node commands use `--project-directory .` to keep the original project name, named volumes, root `.env` and `./tailscale-state` directory.

## Tailscale exit node

1. Until the first GHCR release, build the local image from the checkout with `mise run docker:build` or `docker build -t localhost/gluetun-serverselect-ui:local .`. Repeat after updating the source. The standalone stack only needs the resulting image, [the user Compose file](tailscale-compose/compose.yaml) and your environment file.
2. Copy the template with `cp -n .env.example .env` and run `chmod 600 .env`.
3. Generate a control key with `docker run --rm qmcgaw/gluetun:3.41.4-rc2 genkey`. Set `GLUETUN_API_KEY`, a separate `UI_PASSWORD`, and your [VPN provider settings](https://github.com/qdm12/gluetun-wiki/tree/main/setup/providers).
4. Generate a Tailscale auth key and set `TS_AUTHKEY`. The device identity persists in `./tailscale-state`.
5. Run `docker compose --project-directory . -f tailscale-compose/compose.yaml up -d` or `mise run docker:exit`. The dashboard listens on port 8090 on all host interfaces by default. Set `UI_BIND=127.0.0.1` for local-only access. See [security and authentication](SECURITY.md).
6. [Approve the exit node](https://tailscale.com/docs/features/exit-nodes/configure) in the Tailscale admin console and select it on a test client. Compare the client's public IP with the dashboard. Check that disconnecting the VPN prevents the client from reaching the internet through the host's ordinary connection.
7. Stop the stack with `docker compose --project-directory . -f tailscale-compose/compose.yaml down` or `mise run docker:exit:down`. On Podman, run this before recreating Gluetun so Compose removes Tailscale first.

[Userspace routing](https://tailscale.com/docs/reference/kernel-vs-userspace-routers) supports TCP and UDP with limited ICMP support. Tailscale starts after Gluetun is healthy. Switching interrupts active flows and may temporarily disconnect the exit node. Keep a management path independent of that node.

For a fresh standalone installation outside this checkout, put `compose.yaml` and your private `.env` in the same directory and run `docker compose up -d` there. Tailscale stores its identity beside the Compose file in that case.

## Local development with Gluetun

Configure the VPN and UI credentials from steps 2 and 3 above. No Tailscale key is needed. Start with `mise run docker:up` and stop with `mise run docker:down`. The equivalent Compose commands are

```sh
docker compose -f compose.dev.yaml up -d --build
docker compose -f compose.dev.yaml down
```

## Existing Gluetun installation

Attach the UI to the same private Docker network. Configure the eight routes listed in [tailscale-compose/compose.yaml](tailscale-compose/compose.yaml) in Gluetun's [control server](https://github.com/qdm12/gluetun-wiki/blob/main/setup/advanced/control-server.md). Keep public IP collection enabled. Share the catalog read-only and give UID 65532 write access to the UI's separate data directory. The UI needs no Docker socket or VPN keys.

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

## GitHub Container Registry

The [release workflow](.github/workflows/ci.yml) publishes Linux amd64 and arm64 images to `ghcr.io/syntactic-spice/gluetun-serverselect-ui`. A stable Git tag such as `v0.1.0` produces `v0.1.0`, `0.1.0`, `0.1`, `0`, `latest`, and a short SHA tag. Prereleases keep their version and SHA tags without moving the stable aliases. Publish stable releases in ascending order because each updates `latest`.

### Run a published image

After the first release, set `SERVERSELECT_IMAGE` in your environment file to the published image, for example `ghcr.io/syntactic-spice/gluetun-serverselect-ui:v0.1.0`. Run `docker compose --project-directory . -f tailscale-compose/compose.yaml pull serverselect` and `docker compose --project-directory . -f tailscale-compose/compose.yaml up -d`. The local development build remains independent of this setting.

### Publish a release

Run `mise run release 0.1.0 --dry-run` to validate the build and Compose files without creating or pushing a tag. Once the intended release files are committed, `mise run release 0.1.0` repeats those checks, creates an annotated tag at HEAD, and pushes only that tag to `origin`. GitHub Actions uses its built-in token to publish the images after CI passes. The task accepts a version with or without the leading `v`.

For a manual single-platform build, authenticate to GHCR with your container engine and run `mise run docker:publish`. The default tag is `manual-<short SHA>`. Supply a custom tag such as `mise run docker:publish preview` to override it. Use a separate tag to avoid replacing a multi-platform release. Both `docker:publish` and `docker:pull` accept `--dry-run`. Set `CONTAINER_ENGINE=podman` to use Podman and `GHCR_IMAGE` to override the registry path for a fork.
