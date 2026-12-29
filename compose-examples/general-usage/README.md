# Add ServerSelect to Gluetun

[compose.yaml](compose.yaml) runs both services in one project. ServerSelect reads the Gluetun catalog through a read-only mount and connects to the control API over the shared network. Port 8000 stays private.

## Start both services

From this directory, create a private configuration file and generate a Gluetun control key.

```sh
cp -n .env.example .env
chmod 600 .env
docker run --rm qmcgaw/gluetun:v3.41.4 genkey
```

Follow comments in the `.env`: set `GLUETUN_API_KEY` to the generated key, choose a separate strong `UI_PASSWORD`, and enter your [VPN provider settings](https://github.com/qdm12/gluetun-wiki/tree/latest/setup/providers). The dashboard defaults to port 8090 on all host interfaces. Set `UI_PORT` in `.env` to change the host port and use that port in the dashboard URL. Set `UI_BIND=127.0.0.1` for local access only.

If Gluetun's filter variables (e.g. `SERVER_COUNTRIES`, see [here](https://github.com/qdm12/gluetun-wiki/tree/latest/setup/providers)) are enabled, ServerSelect uses them as default filters on startup. You can override them in the filters UI or use **Clear all** to show the full catalog for your provider

Start the stack and wait for Gluetun’s health check to pass.

```sh
docker compose up -d --wait
```

Sign in to [ServerSelect](http://localhost:8090) as `admin` with your UI password.

Use `docker compose stop serverselect` to stop only the dashboard and `docker compose start serverselect` to restart it. Use `docker compose down` to remove both containers and keep their volumes.

## Add ServerSelect to an existing Compose project

Copy the `serverselect` service and the `state` volume declaration into your project. Use the same network as Gluetun and mount its catalog at `/gluetun:ro`. Configure the control role shown in `compose.yaml` on Gluetun and keep public IP collection enabled.

Set the matching `GLUETUN_API_KEY` and a separate `UI_PASSWORD` in your project’s `.env`. Adjust `GLUETUN_URL` if the control server uses a different address from `http://gluetun:8000`. Apply the Gluetun changes before starting the dashboard with `docker compose up -d serverselect`.
