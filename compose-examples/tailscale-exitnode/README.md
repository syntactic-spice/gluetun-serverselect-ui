# Tailscale VPN exit node
An exit node allows other devices in your tailnet to access the internet through it. A VPN exit node sends that traffic via a VPN. Tailscale supports Mullvad VPN nodes by default, but you can also use other providers via this setup.

There are two ways to set this up. Say you were accessing a webpage through the exit node
1. Both internet and tailnet traffic go through VPN
```
Webpage -> VPN (down) -> [Exit node] -> VPN (up) -> [Device]
[] : tailnet
```
Your device's download speed is limited by VPN upload, which can be a major bottleneck.

2. Only internet traffic goes through VPN
```
Webpage -> VPN (down) -> [Exit node] -> [Device]
```
Since tailnet traffic is encrypted anyway, you may find it acceptable to not have it go via VPN. However, Tailscale's servers, relays and your tailnet peers can see the exit node's real public IP.

Approach #1 is probably more widely compatible, but in my testing #2 was significantly faster.
Both have the same setup steps.

## Setup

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
5. Enter above values in your `.env` file, leaving any unneeded fields empty or default. Follow comments in that file.
    - See [`SECURITY.md`](../../SECURITY.md) for authentication options for the web UI.
6. Start the project
    - Approach #1 - `docker compose -f compose.exitnode.yaml up -d`
    - Approach #2 - `docker compose -f compose.exitnode-direct.yaml up -d`.
7. [Approve the exit node](https://tailscale.com/docs/features/exit-nodes/configure) in the Tailscale admin console.
8. You can now access the UI on docker host's IP on port 8090 by default. For basic auth, sign in as `admin` with your UI password.
9. Keep a separate management connection available during testing. Select the exit node on a test client and compare its public IP with the dashboard. Disconnect the VPN in ServerSelect and check that the client loses internet access. Reconnect the VPN, then restart the Gluetun container with `docker restart` while the client repeatedly checks its public IP. Requests may fail, but your real IP should never appear.
10. When stopping the stack, use the same file you used to start it
    - Approach #1 — `docker compose -f compose.exitnode.yaml down`
    - Approach #2 — `docker compose -f compose.exitnode-direct.yaml down`

## Details

Approach #1 uses [userspace routing](https://tailscale.com/docs/reference/kernel-vs-userspace-routers), which supports TCP and UDP with limited ICMP support. Tailscale starts after Gluetun is healthy. Switching interrupts active flows and may temporarily disconnect the exit node.

Tailscale shares the Gluetun container's network in this approach. Stopping, starting or switching the VPN in ServerSelect is fine, but if the Gluetun container itself restarts (e.g. after a crash or `docker restart`), the exit node stays offline until you restart Tailscale with `docker compose -f compose.exitnode.yaml restart tailscale`. To restart Gluetun by hand, use `docker compose -f compose.exitnode.yaml restart gluetun`, which restarts Tailscale too.

In Approach #2, Tailscale uses the host’s ordinary network path for connections to peers, relays and Tailscale’s control service. The node routes forwarded IPv4 traffic from exit-node clients through Gluetun and blocks forwarded IPv6 traffic. To avoid leaks while Gluetun restarts, Tailscale sends this traffic to a fixed MAC address that Gluetun adopts only after it blocks forwarding outside the VPN. Both network containers need access to `/dev/net/tun`.

The default Docker subnet is `10.203.247.0/28`. If it overlaps a LAN, VPN or Docker network, set `EXIT_NETWORK_PREFIX` to three unused private IPv4 octets, such as `10.42.99`. On legacy iptables kernels, set `TS_FIREWALL_MODE=iptables`.
