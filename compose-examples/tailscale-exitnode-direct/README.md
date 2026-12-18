# Tailscale exit node with tailnet connections outside the VPN

Tailscale uses the host’s ordinary network path for connections to peers, relays and Tailscale’s control service. The node routes forwarded IPv4 traffic from exit-node clients through Gluetun and blocks forwarded IPv6 traffic. Both network containers need access to `/dev/net/tun`.

The default Docker subnet is `10.203.247.0/28`. If it overlaps a LAN, VPN or Docker network, set `EXIT_NETWORK_PREFIX` to three unused private IPv4 octets, such as `10.42.99`. On legacy iptables kernels, set `TS_FIREWALL_MODE=iptables`.

From this directory, create a private configuration file and generate a Gluetun control key.

```sh
cp -n .env.example .env
chmod 600 .env
docker run --rm qmcgaw/gluetun:3.41.4-rc2 genkey
```

In `.env`, set `GLUETUN_API_KEY` to the generated key, choose a separate strong `UI_PASSWORD`, and enter your [VPN provider settings](https://github.com/qdm12/gluetun-wiki/tree/main/setup/providers). The dashboard listens on all host interfaces by default. Set `UI_BIND=127.0.0.1` for local access only.

Set `TS_AUTHKEY` to a Tailscale auth key and optionally change `TS_HOSTNAME`. Run `docker compose up -d`. Tailscale starts once Gluetun is healthy and saves its identity in a named volume.

[Approve the exit node](https://tailscale.com/docs/features/exit-nodes/configure) in the Tailscale admin console. Open [ServerSelect](http://localhost:8090) as `admin` with your UI password. Select the exit node on a test client and compare its public IP with the dashboard. Disconnect the VPN and check that the client loses internet access. Keep a separate management connection available during testing.

Run `docker compose down` to stop the stack.
