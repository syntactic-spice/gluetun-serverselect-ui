# Tailscale exit node with tailnet connections through the VPN

Tailscale shares Gluetun’s network namespace. Both the internet traffic forwarded for exit-node clients and this node’s own connections to remote peers, relays and Tailscale’s control service use the VPN. Switching VPN servers can temporarily disconnect the node from the tailnet.

This stack uses [userspace routing](https://tailscale.com/docs/reference/kernel-vs-userspace-routers), which supports TCP and UDP with limited ICMP support.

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
