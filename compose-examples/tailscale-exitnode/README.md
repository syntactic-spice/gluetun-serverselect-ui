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
Since tailnet traffic is encrypted anyway, you may find it acceptable to not have it go via VPN.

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
6. Optionally replace named volumes with bind mounts in `compose.exitnode.yaml` or `compose.exitnode-direct.yaml`. Mount the same catalog directory at `/gluetun` in both services and keep it read-only in ServerSelect.
7. For Approach #1 run `docker compose -f compose.exitnode.yaml up -d`. For Approach #2 run `docker compose -f compose.exitnode-direct.yaml up -d`.
8. In Tailscale machines console, approve the new exit node. See [Tailscale's exit node guide](https://tailscale.com/docs/features/exit-nodes/configure).
9. In the Tailscale client device, enable the exit node. Check client public IP against server select UI. Check that disconnecting in the UI prevents the client from accessing the internet.
10. Stop the stack using the same file you used to start it.
    - Approach #1 — `docker compose -f compose.exitnode.yaml down`
    - Approach #2 — `docker compose -f compose.exitnode-direct.yaml down`

## Details

Approach #1 uses [Userspace routing](https://tailscale.com/docs/reference/kernel-vs-userspace-routers) which supports TCP and UDP with limited ICMP support. Tailscale starts after Gluetun is healthy. Switching interrupts active flows and may temporarily disconnect the exit node. Keep a management path independent of that node.

Tailscale uses the host’s ordinary network path for connections to peers, relays and Tailscale’s control service. The node routes forwarded IPv4 traffic from exit-node clients through Gluetun and blocks forwarded IPv6 traffic. Both network containers need access to `/dev/net/tun`.

The default Docker subnet is `10.203.247.0/28`. If it overlaps a LAN, VPN or Docker network, set `EXIT_NETWORK_PREFIX` to three unused private IPv4 octets, such as `10.42.99`. On legacy iptables kernels, set `TS_FIREWALL_MODE=iptables`.

[Approve the exit node](https://tailscale.com/docs/features/exit-nodes/configure) in the Tailscale admin console. Open [ServerSelect](http://localhost:8090) as `admin` with your UI password. Select the exit node on a test client and compare its public IP with the dashboard. Disconnect the VPN and check that the client loses internet access. Keep a separate management connection available during testing.
