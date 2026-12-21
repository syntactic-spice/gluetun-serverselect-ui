# Gluetun ServerSelect WebUI

A container that provides a server picker UI for a single [Gluetun](https://github.com/passteque/gluetun) instance. Shows only the servers available for the configured VPN provider. Other WebUIs didn't give me a way to switch servers. You can use it wherever you use Gluetun.

My main use case is in a self-hosted **Tailscale VPN exit node** (similar to Mullvad exit nodes, but with a different provider) so internet traffic can still go through a VPN when connected to tailnet. I've also provided that setup [as an example](#example-tailscale-vpn-exit-node-setup).

---
## Features
* ✨ **Change servers** without restarting the container
* Start/stop/reconnect VPN
* Measure and sort servers by **latency**. **Test latency** checks all matching pages in the background. Each endpoint gets three sequential TCP connection attempts on port 443, with a two-second timeout per attempt. The dashboard shows the median of successful samples or `N/A` if all three fail. Servers sharing an IP share one set of samples. Successful measurements are cached for 15 minutes. Click an individual latency value to retest that server.
* Tests covering more than 100 uncached servers ask for confirmation. You can cancel at any time and keep completed results. **Fastest** uses the available measurements.
* Search, filter and sort by **city and country**
* View connection **status**, public IP, forwarded port, VPN health, protocol
* **Favorites** and recents
* Supports no auth, basic password auth, and **reverse-proxy forward auth** for UI access
* Responsive design (mobile support)

---
## Screenshots
| Desktop and mobile UI |
| :---: |
| ![Gluetun ServerSelect desktop and mobile](assets/dashboard.png) |


| Filters |
| :---: |
| ![Filters](assets/filters.png) |

| Connection status |
| :---: |
| ![VPN connected](assets/hero-connected.png) |
| ![VPN disconnected](assets/hero-disconnected.png) |

## Usage
You can get the compose files [here](compose-examples/general-usage) or copy them below.
These are assumed to be two separate compose projects (your gluetun project + separate webui) with a shared `.env` file. But you could also combine them into the same compose file.

* Recommend `gluetun:3.41.4-rc2` or later, since it fixes [this bug](https://github.com/passteque/gluetun/pull/3485)
* Attach to the same docker network as your Gluetun instance
* Use a shared volume/mount for the server catalog (`/gluetun` inside your gluetun container)
* Set optional server filters on Gluetun only. See the [provider settings](https://github.com/qdm12/gluetun-wiki/tree/main/setup/providers) for supported values.

ServerSelect opens with Gluetun’s current filters, which can include a specific hostname or city from a previous switch. Use **Clear all** to browse the full catalog for the configured provider and protocol. Available filters depend on the catalog. Editing them only changes the list until you select a server. Your filters stay in place while you browse, even after switching.

Anyone with dashboard access can override these defaults, including plan filters such as `FREE_ONLY`. Your VPN account still needs access to the selected server. A failed switch triggers an attempt to restore the previous selection.

|  `.env` file: |
| :---: |

```dotenv
# .env

######## Shared variables ########
# Generate API key by running
# docker run --rm qmcgaw/gluetun:3.41.4-rc2 genkey
GLUETUN_API_KEY=

######## ServerSelect WebUI variables ########
# Gluetun control server URL, without /v1
GLUETUN_URL=http://gluetun:8000
# Set UI_BIND to 127.0.0.1 to restrict to localhost e.g. when using a reverse proxy
UI_BIND=
# Published dashboard port on the host
UI_PORT=8090
# AUTH_MODE = none|basic|forward
AUTH_MODE=basic
# Password for basic auth. Username is always `admin`
UI_PASSWORD=
# For forward auth mode, e.g. 172.28.0.10/32
TRUSTED_PROXIES=
# If using a bind mount instead of a volume for serverselect's /data
# you may need to match its numeric owner UID:GID.
# SERVERSELECT_USER=1000:1000

######## Gluetun variables ########
VPN_SERVICE_PROVIDER=windscribe
# VPN_TYPE = wireguard|openvpn
VPN_TYPE=wireguard
# Optional Gluetun defaults, e.g. Netherlands,Germany and Amsterdam,Berlin
SERVER_REGIONS=
SERVER_CITIES=
WIREGUARD_PRIVATE_KEY=
WIREGUARD_PRESHARED_KEY=
WIREGUARD_ADDRESSES=
# For VPN_TYPE=openvpn use generated OpenVPN credentials instead.
OPENVPN_USER=
OPENVPN_PASSWORD=
```

| `compose.serverselect.yaml`: |
| :---: |

```yaml
# compose.serverselect.yaml

name: gluetun-dashboard

services:
  serverselect:
    user: "${SERVERSELECT_USER:-65532:65532}"
    image: ghcr.io/syntactic-spice/gluetun-serverselect-ui:latest
    restart: unless-stopped
    ports:
      - "${UI_BIND:-0.0.0.0}:${UI_PORT:-8090}:8090"
    read_only: true
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    environment:
      GLUETUN_URL: ${GLUETUN_URL:-}
      GLUETUN_API_KEY: ${GLUETUN_API_KEY:?Generate a Gluetun API key}
      AUTH_MODE: ${AUTH_MODE:-basic}
      UI_PASSWORD: ${UI_PASSWORD:-}
      TRUSTED_PROXIES: ${TRUSTED_PROXIES:-}
      PROBE_CONCURRENCY: ${PROBE_CONCURRENCY:-16}
    volumes:
      - catalog:/gluetun:ro
      - state:/data

# Match the network and catalog volume created by compose.gluetun.yaml.
networks:
  default:
    external: true
    name: gluetun_default

volumes:
  catalog:
    external: true
    name: gluetun_catalog
  state:
```

| `compose.gluetun.yaml`, adapt to your project: |
| :---: |

```yaml
name: gluetun

services:
  gluetun:
    # Includes Gluetun #3485, which prevents cancelled startup checks from
    # restarting the VPN during server changes.
    image: qmcgaw/gluetun:3.41.4-rc2
    cap_add: [NET_ADMIN]
    devices: [/dev/net/tun:/dev/net/tun]
    restart: unless-stopped
    # Podman may not inherit a health check from the image.
    healthcheck:
      test: ["CMD", "/gluetun-entrypoint", "healthcheck"]
      interval: 10s
      timeout: 5s
      retries: 3
      start_period: 60s
    environment:
      VPN_SERVICE_PROVIDER: ${VPN_SERVICE_PROVIDER:-windscribe}
      VPN_TYPE: ${VPN_TYPE:-wireguard}
      SERVER_REGIONS: ${SERVER_REGIONS:-}
      SERVER_CITIES: ${SERVER_CITIES:-}
      WIREGUARD_PRIVATE_KEY: ${WIREGUARD_PRIVATE_KEY:-}
      WIREGUARD_PRESHARED_KEY: ${WIREGUARD_PRESHARED_KEY:-}
      WIREGUARD_ADDRESSES: ${WIREGUARD_ADDRESSES:-}
      OPENVPN_USER: ${OPENVPN_USER:-}
      OPENVPN_PASSWORD: ${OPENVPN_PASSWORD:-}
      UPDATER_PERIOD: 480h
    configs:
      - source: control
        target: /gluetun/auth/config.toml
    volumes:
      - catalog:/gluetun

# Add permissions to allow the ui container to control Gluetun via the API KEY
configs:
  control:
    content: |
      [[roles]]
      name = "serverselect"
      routes = ["GET /v1/vpn/settings", "PUT /v1/vpn/settings", "GET /v1/vpn/status", "PUT /v1/vpn/status", "GET /v1/publicip/ip", "GET /v1/portforward", "GET /v1/updater/status", "PUT /v1/updater/status"]
      auth = "apikey"
      apikey = "${GLUETUN_API_KEY:?Generate a Gluetun API key}"
volumes:
  catalog:
```
### Optional ServerSelect settings

Add these settings to the `environment` section of the `serverselect` service. Compose only passes values from `.env` to the container when the service references them.

| Setting | Default or purpose |
| --- | --- |
| `GLUETUN_API_KEY_FILE` | Path inside the container to a file containing the Gluetun API key (e.g. if using docker secrets instead of env var). |
| `UI_PASSWORD_FILE` | Path inside the container to a file containing the basic auth password. |
| `SERVERS_PATH` | `/gluetun`, containing `servers.json` or `servers/<provider>.json` |
| `DATA_DIR` | `/data` in the image. State is saved atomically to `state.json`. |
| `PROBE_CONCURRENCY` | 16 simultaneous connections, configurable from 1 through 32 |
| `LISTEN_ADDR` | `:8090` inside the container |
| `MOCK` | `false`. Enable only for an isolated demo. |

The UI polls Gluetun every five seconds and streams changes to the browser. If the containers are restarted, Gluetun is automatically switched to the last remembered connection.

See [security and reverse proxy setup](SECURITY.md).

## Example: Tailscale VPN exit node setup
See [here](compose-examples/tailscale-exitnode) for step-by-step instructions.
## Try the UI demo

With [mise](https://mise.jdx.dev/) installed, review and trust the project configuration, then run

```sh
mise trust
mise install
mise run setup
mise run dev
```
