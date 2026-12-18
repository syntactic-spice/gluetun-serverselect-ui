# Add ServerSelect to Gluetun

The two files run as separate Compose projects. You can start and stop the dashboard independently of Gluetun and the applications using it.

## Try both projects

From this directory, create a private configuration file and generate a Gluetun control key.

```sh
cp -n .env.example .env
chmod 600 .env
docker run --rm qmcgaw/gluetun:3.41.4-rc2 genkey
```

In `.env`, set `GLUETUN_API_KEY` to the generated key, choose a separate strong `UI_PASSWORD`, and enter your [VPN provider settings](https://github.com/qdm12/gluetun-wiki/tree/main/setup/providers). The dashboard listens on all host interfaces by default. Set `UI_BIND=127.0.0.1` for local access only.

Start Gluetun and the sample BusyBox web server first. Then start the dashboard.

```sh
docker compose -f compose.gluetun.yaml up -d --wait
docker compose -f compose.serverselect.yaml up -d
```

The [demo page](http://127.0.0.1:8080) runs in Gluetun’s network namespace. Sign in to [ServerSelect](http://localhost:8090) as `admin` with your UI password. The dashboard joins Gluetun’s Docker network and mounts its catalog read-only. Port 8000 stays private.

Stop the dashboard first so Docker can remove the shared network.

```sh
docker compose -f compose.serverselect.yaml down
docker compose -f compose.gluetun.yaml down
```

## Connect to your own Gluetun

Skip the demo project. Configure the control role shown in `compose.gluetun.yaml` on your Gluetun instance and keep public IP collection enabled. Copy `.env.example` to `.env`, restrict it to your account, and set the matching `GLUETUN_API_KEY` and a separate `UI_PASSWORD`. Leave VPN credentials blank.

In `compose.serverselect.yaml`, replace `gluetun-demo_default` and `gluetun-demo_catalog` with your network and catalog volume names. For a bind-mounted catalog, replace `catalog:/gluetun:ro` with the corresponding read-only host path and remove the external catalog declaration. Adjust `GLUETUN_URL` if your service uses a different hostname or port.

Run `docker compose -f compose.serverselect.yaml up -d`.
