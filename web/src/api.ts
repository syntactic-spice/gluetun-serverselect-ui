import { useEffect, useState } from "react";
import { normalize, type Server, type State } from "./model";
export type Action =
  | { action: "switch" | "favorite"; id: string }
  | { action: "random"; country: string; city: string; region: string }
  | { action: "connect" | "disconnect" | "reconnect" | "refresh" }
  | { action: "probe"; ids: string[] };

async function request<T>(path: string, action?: Action): Promise<T> {
  const r = await fetch(
    "/api/" + path,
    action
      ? {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(action),
        }
      : { cache: "no-store" },
  );
  if (!r.ok)
    throw new Error(
      (await r.json().catch(() => ({}))).error ||
        `Request failed (${r.status})`,
    );
  return r.json();
}
export function useDashboard() {
  const [state, setState] = useState<State>();
  const [servers, setServers] = useState<Server[]>([]);
  const [offline, setOffline] = useState(false);
  const [error, setError] = useState("");
  const [catalogError, setCatalogError] = useState("");
  const [pending, setPending] = useState(false);
  const [version, reload] = useState(0);
  useEffect(() => {
    let live = true,
      stream: EventSource | undefined;
    function start() {
      stream = new EventSource("/api/events");
      stream.onmessage = (e) => {
        setState(normalize(JSON.parse(e.data)));
        setOffline(false);
      };
      stream.onerror = () => setOffline(true);
    }
    request<State>("state")
      .then((s) => {
        if (live) setState(normalize(s));
      })
      .catch(() => {
        if (live) setOffline(true);
      })
      .finally(() => {
        if (live) start();
      });
    return () => {
      live = false;
      stream?.close();
    };
  }, []);
  const refreshing = state?.busy?.toLowerCase().includes("refresh");
  const provider = state?.status.provider;
  useEffect(() => {
    if (provider === undefined || refreshing) return;
    let live = true;
    request<Server[]>("servers")
      .then((rows) => {
        if (live) {
          setServers(rows ?? []);
          setCatalogError("");
        }
      })
      .catch((e) => {
        if (live) setCatalogError(e.message);
      });
    return () => {
      live = false;
    };
  }, [
    provider,
    state?.source,
    state?.status.protocol,
    state?.status.state,
    refreshing,
    version,
  ]);
  async function send(action: Action) {
    if (pending) return;
    setPending(true);
    setError("");
    try {
      await request("action", action);
      const latest = normalize(await request<State>("state"));
      setState(latest);
      if (action.action === "refresh") reload((v) => v + 1);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Unable to reach Gluetun");
    } finally {
      setPending(false);
    }
  }
  return {
    state,
    servers,
    offline,
    error,
    catalogError,
    pending,
    send,
    clear: () => {
      setError("");
      reload((v) => v + 1);
    },
  };
}
