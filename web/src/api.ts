import { useEffect, useState } from "react";
import { normalize, type Filters, type Server, type State } from "./model";
export type Action =
  | { action: "settings"; themeOverride: string }
  | { action: "settings"; themeMode: string }
  | { action: "settings"; labelOverride: string }
  | { action: "settings"; restoreOnStartup: boolean }
  | { action: "switch"; id: string; filters: Filters }
  | { action: "random"; filters: Filters; ids?: string[] }
  | { action: "favorite"; id: string }
  | { action: "connect" | "disconnect" | "reconnect" | "refresh" }
  | { action: "cancel-probe" }
  | { action: "probe"; ids: string[]; confirmed?: number; force?: boolean };

type ActionResult = {
  confirm?: { servers: number; probes: number; minutes: number };
};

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
  const [catalog, setCatalog] = useState<{
    session: string;
    rows: Server[];
  }>();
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
  const protocol = state?.status.protocol;
  const session = [provider, protocol, state?.catalogSession].join("/");
  useEffect(() => {
    if (!provider || !protocol || refreshing) return;
    let live = true;
    request<Server[]>("servers")
      .then((rows) => {
        if (live) {
          setCatalog({ session, rows: rows ?? [] });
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
    state?.catalogRevision,
    session,
    protocol,
    state?.status.state,
    refreshing,
    version,
  ]);
  async function send(action: Action, onSuccess?: () => void) {
    if (pending) return;
    setPending(true);
    setError("");
    try {
      const result = await request<ActionResult>("action", action);
      if (result.confirm) return result.confirm;
      const latest = normalize(await request<State>("state"));
      setState(latest);
      onSuccess?.();
      if (action.action === "refresh") reload((v) => v + 1);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Unable to reach Gluetun");
    } finally {
      setPending(false);
    }
  }
  return {
    state,
    session,
    servers: catalog?.session === session ? catalog.rows : [],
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
