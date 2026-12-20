import { useEffect, useRef, useState, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import {
  Activity,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronLeft,
  ChevronRight,
  Clock3,
  Earth,
  History,
  LoaderCircle,
  Moon,
  Power,
  Radio,
  RefreshCw,
  RotateCw,
  Search,
  ShieldCheck,
  ShieldOff,
  Shuffle,
  SlidersHorizontal,
  Star,
  Sun,
  X,
  Zap,
} from "lucide-react";
import countries from "i18n-iso-countries";
import en from "i18n-iso-countries/langs/en.json";
import { Button } from "./components/ui/button";
import { Landscape } from "./Landscape";
import {
  elapsed,
  fastest,
  filterServers,
  type Filter,
  type Location,
  type Server,
  type Sort,
} from "./model";
import { useDashboard, type Action } from "./api";
import "@fontsource-variable/manrope/index.css";
import "@fontsource-variable/jetbrains-mono/index.css";
import "./style.css";

countries.registerLocale(en);
const flags = import.meta.glob<string>(
  "../node_modules/flag-icons/flags/4x3/*.svg",
  { eager: true, query: "?url", import: "default" },
);
function Flag({ location }: { location: Location }) {
  const place = (location.country || location.region || "").replace(
    /^(US|Canada) (East|West|Central)$/,
    "$1",
  );
  const code =
    ({ US: "us", UK: "gb", USA: "us" } as Record<string, string>)[place] ||
    countries.getAlpha2Code(place, "en")?.toLowerCase();
  const src = flags[`../node_modules/flag-icons/flags/4x3/${code}.svg`];
  return src ? (
    <img src={src} className="flag" alt="" />
  ) : (
    <Earth className="flag" />
  );
}
const empty = { country: "", region: "", city: "" };
function places(s: Location) {
  return [...new Set([s.country, s.region, s.city].filter(Boolean))];
}
function label(s: Location) {
  return places(s).join(", ");
}
function uptimeData(now: string) {
  return new Date(now).toLocaleString();
}
function Uptime({ since }: { since: string }) {
  const [now, tick] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => tick(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return <>{elapsed(since, now)}</>;
}
function Modal({
  title,
  children,
  close,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
  }, []);
  return (
    <dialog
      ref={ref}
      onCancel={close}
      aria-label={title}
      onClick={(e) => {
        if (e.target === e.currentTarget) close();
      }}
    >
      <div className="p-5">
        <div className="flex justify-between items-center mb-4">
          <h2>{title}</h2>
          <Button
            size="icon"
            variant="ghost"
            onClick={close}
            aria-label="Close"
          >
            <X />
          </Button>
        </div>
        {children}
      </div>
    </dialog>
  );
}
const pageSize = 20;
const progress: Record<string, string> = {
  switch: "Switching server…",
  random: "Switching server…",
  restore: "Restoring server…",
  probe: "Testing latency…",
  refresh: "Refreshing servers…",
  disconnect: "Disconnecting…",
  reconnect: "Reconnecting…",
  connect: "Connecting…",
};
function OfflineNotice({ initial = false }: { initial?: boolean }) {
  return (
    <div className="notice" role="alert">
      <span>
        {initial
          ? "Unable to reach the dashboard. Retrying…"
          : "Dashboard connection lost. Reconnecting…"}
      </span>
      <Button
        size="sm"
        variant="outline"
        onClick={() => window.location.reload()}
      >
        <RefreshCw />
        Refresh page
      </Button>
    </div>
  );
}
function App() {
  const { state, servers, error, catalogError, offline, pending, send, clear } =
    useDashboard();
  const [light, setLight] = useState(localStorage.getItem("theme") === "light");
  const [tab, setTab] = useState<Filter>("All");
  const [query, setQuery] = useState("");
  const [location, setLocation] = useState(empty);
  const [filters, setFilters] = useState(false);
  const [sort, setSort] = useState<Sort | null>(null);
  const [asc, setAsc] = useState(true);
  const [page, setPage] = useState(0);
  const [history, setHistory] = useState(false);
  const [selection, select] = useState<{
    action: Action;
    title: string;
    description: string;
  }>();
  useEffect(() => {
    document.documentElement.dataset.theme = light ? "light" : "dark";
    localStorage.setItem("theme", light ? "light" : "dark");
  }, [light]);
  useEffect(() => setPage(0), [tab, query, location, sort, asc]);
  const theme = light ? "dark" : "light";
  const header = (
    <header>
      <div className="wrap flex items-center justify-between gap-2">
        <div className="brand flex gap-2.5 items-center">
          <img width="33" height="37" src="/mark.svg" alt="" />
          <div>
            Gluetun <span>ServerSelect</span>
          </div>
        </div>
        <div className="flex items-center gap-2">
          {state?.mock && <span className="demo">Demo</span>}
          <Button
            variant="ghost"
            aria-label="Activity history"
            title="Activity history"
            onClick={() => setHistory(true)}
            disabled={!state}
          >
            <History />
            <span className="hide-mobile">Activity</span>
          </Button>
          <Button
            variant="outline"
            size="icon"
            onClick={() => setLight(!light)}
            title={`Use ${theme} theme`}
            aria-label={`Use ${theme} theme`}
          >
            {light ? <Moon /> : <Sun />}
          </Button>
        </div>
      </div>
    </header>
  );
  if (!state)
    return (
      <>
        {header}
        <main className="wrap mt-10">
          {offline ? (
            <OfflineNotice initial />
          ) : (
            <span role="status">Loading connection…</span>
          )}
        </main>
      </>
    );
  const { status: s, busy, latency, favorites } = state;
  const unknown = offline || s.state === "unknown";
  const connected = !unknown && s.state === "connected";
  const waiting = Boolean(pending || busy || s.state === "connecting");
  // A timeout can leave Gluetun running without a public IP. Let the user
  // choose a working server once the switch and rollback have both ended.
  const recovering =
    !unknown && s.state === "connecting" && !!state.error && !busy && !pending;
  const locked = (waiting && !recovering) || unknown;
  const rows = filterServers(servers, state, tab, query, location, sort, asc);
  const best = fastest(rows, latency);
  const last = Math.max(0, Math.ceil(rows.length / pageSize) - 1),
    index = Math.min(page, last);
  const shown = rows.slice(index * pageSize, (index + 1) * pageSize);
  function pager(position: "above" | "below") {
    return (
      last > 0 && (
        <nav className="pager" aria-label={`Server pages ${position} table`}>
          <span>
            {index * pageSize + 1}–{index * pageSize + shown.length} of{" "}
            {rows.length}
          </span>
          <Button
            variant="outline"
            size="sm"
            aria-label="Previous page"
            disabled={!index}
            onClick={() => setPage(index - 1)}
          >
            <ChevronLeft />
          </Button>
          <Button
            variant="outline"
            size="sm"
            aria-label="Next page"
            disabled={index === last}
            onClick={() => setPage(index + 1)}
          >
            <ChevronRight />
          </Button>
        </nav>
      )
    );
  }
  function order(key: Sort) {
    setAsc(key === sort ? !asc : true);
    setSort(key);
  }
  function sortButton(key: Sort, name: string) {
    const Arrow = key !== sort ? ArrowUpDown : asc ? ArrowUp : ArrowDown;
    return (
      <button onClick={() => order(key)} className="flex items-center gap-1.5">
        {name}
        <Arrow size={13} />
      </button>
    );
  }
  function choose(item: Server) {
    select({
      action: { action: "switch", id: item.id },
      title: "Connect to " + (label(item) || item.hostname) + "?",
      description: item.hostname,
    });
  }
  function confirmReconnect() {
    select({
      title: "Reconnect VPN?",
      description: "Restarting the VPN may interrupt active connections.",
      action: { action: "reconnect" },
    });
  }
  function reset() {
    setLocation(empty);
    setQuery("");
    setTab("All");
  }
  const activeFilters = Object.values(location).filter(Boolean).length;
  const notice = error || catalogError || state.error;
  const provider = s.provider?.replace(/^./, (c) => c.toUpperCase());
  const protocol = /wireguard/i.test(s.protocol)
    ? "WireGuard"
    : /openvpn/i.test(s.protocol)
      ? "OpenVPN"
      : s.protocol;
  const sortedHistory = [...state.history].sort(
    (a, b) => Date.parse(b.time) - Date.parse(a.time),
  );
  return (
    <>
      {header}
      <main className="wrap">
        <h1 className="sr-only">VPN server dashboard</h1>
        {offline ? (
          <OfflineNotice />
        ) : (
          notice && (
            <div role="alert" className="notice">
              {notice}
              {(error || catalogError) && (
                <Button variant="ghost" size="sm" onClick={clear}>
                  {catalogError ? "Retry" : "Dismiss"}
                </Button>
              )}
            </div>
          )
        )}
        <section className="hero" aria-label="Current VPN connection">
          <div className="scene">
            <Landscape
              scene={
                unknown || notice
                  ? "storm"
                  : s.state === "disconnected"
                    ? "dusk"
                    : "day"
              }
            />
            <div className="hero-content">
              <div
                className={`connection ${connected && !waiting ? "online" : ""}`}
                role="status"
              >
                {waiting ? (
                  <LoaderCircle size={18} className="animate-spin" />
                ) : connected ? (
                  <ShieldCheck size={19} />
                ) : (
                  <ShieldOff size={18} />
                )}
                {unknown
                  ? "Status unknown"
                  : progress[busy] || s.state || "Unavailable"}
              </div>
              <div className="place">
                {connected && <Flag location={s} />}
                <strong>
                  {connected
                    ? label(s) || s.hostname || "VPN connected"
                    : recovering
                      ? "Connection unverified"
                      : waiting
                        ? "Updating connection…"
                        : unknown
                          ? "Connection status unavailable"
                          : "No active connection"}
                </strong>
              </div>
              <p className="host">
                {connected
                  ? s.hostname || "Hostname unavailable"
                  : unknown
                    ? "Waiting for a status update…"
                    : "Select a server below to connect"}
              </p>
              <div className="connection-actions flex gap-2.5 mt-5">
                <Button
                  disabled={locked}
                  variant={connected ? "outline" : "default"}
                  onClick={() =>
                    connected
                      ? select({
                          title: "Disconnect VPN?",
                          description: "The current VPN session will end.",
                          action: { action: "disconnect" },
                        })
                      : recovering
                        ? confirmReconnect()
                        : send({ action: "connect" })
                  }
                >
                  <Power />
                  {connected
                    ? "Disconnect"
                    : recovering
                      ? "Reconnect"
                      : "Connect"}
                </Button>
                {connected && (
                  <Button
                    disabled={locked}
                    variant="ghost"
                    onClick={confirmReconnect}
                  >
                    <RotateCw />
                    Reconnect
                  </Button>
                )}
              </div>
            </div>
          </div>
          <dl className="facts">
            {[
              ["Public IP", connected ? s.ip : ""],
              ["Provider", provider],
              ["Protocol", protocol],
              ["Uptime", connected ? <Uptime since={state.since} /> : null],
              ["Forwarded port", connected ? s.port : null],
              [
                "Health",
                <span className={!unknown && s.healthy ? "good" : "warn"}>
                  <i />
                  {unknown ? "Unknown" : s.healthy ? "Healthy" : "Unhealthy"}
                </span>,
              ],
            ].map(([k, v]) => (
              <div key={String(k)}>
                <dt>{k}</dt>
                <dd>{v || "—"}</dd>
              </div>
            ))}
          </dl>
        </section>
        <section aria-label="VPN servers">
          <div className="titlebar flex justify-between items-center">
            <div className="flex items-center gap-3">
              <h2>Servers</h2>
              <span className="count">{rows.length}</span>
            </div>
            <div className="flex gap-1">
              <Button
                variant="ghost"
                size="sm"
                title="Refresh server list"
                aria-label="Refresh server list"
                disabled={locked}
                onClick={() => send({ action: "refresh" })}
              >
                <RefreshCw />
                <span className="hide-mobile">Refresh</span>
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={locked || !shown.length}
                title="Test latency for this page"
                onClick={() =>
                  send({ action: "probe", ids: shown.map((r) => r.id) })
                }
              >
                <Activity />
                Test latency
              </Button>
            </div>
          </div>
          <div className="tools">
            <div className="tabs">
              {(["All", "Favorites", "Recent"] as const).map((t) => (
                <button
                  key={t}
                  aria-pressed={tab === t}
                  onClick={() => setTab(t)}
                >
                  {t === "Favorites" ? (
                    <Star />
                  ) : t === "Recent" ? (
                    <Clock3 />
                  ) : (
                    <Earth />
                  )}
                  {t === "All" ? "All servers" : t}
                </button>
              ))}
            </div>
            <div className="search">
              <Search size={17} />
              <input
                type="search"
                placeholder="Search servers…"
                aria-label="Search servers"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>
            <Button
              variant="outline"
              className={filters || activeFilters ? "text-accent" : ""}
              aria-expanded={filters}
              onClick={() => setFilters(!filters)}
            >
              <SlidersHorizontal />
              Filters{activeFilters ? " · " + activeFilters : ""}
            </Button>
          </div>
          {filters && (
            <div className="filters">
              {(["country", "region", "city"] as const).map((key, i) => {
                const values = [
                  ...new Set(
                    servers
                      .filter(
                        (r) =>
                          (i === 0 ||
                            !location.country ||
                            r.country === location.country) &&
                          (i < 2 ||
                            !location.region ||
                            r.region === location.region),
                      )
                      .map((s) => s[key])
                      .filter(Boolean),
                  ),
                ].sort();
                return (
                  values.length > 0 && (
                    <label key={key}>
                      {key}
                      <select
                        value={location[key]}
                        onChange={(e) =>
                          setLocation({
                            ...location,
                            ...(i < 2 ? { city: "" } : {}),
                            ...(i === 0 ? { region: "" } : {}),
                            [key]: e.target.value,
                          })
                        }
                      >
                        <option value="">Any</option>
                        {values.map((v) => (
                          <option key={v}>{v}</option>
                        ))}
                      </select>
                    </label>
                  )
                );
              })}
              <Button size="sm" variant="ghost" onClick={reset}>
                Reset
              </Button>
              <div className="flex gap-2">
                <Button
                  size="sm"
                  variant="outline"
                  title="Choose the lowest measured latency in these results"
                  disabled={locked || !best}
                  onClick={() => choose(best)}
                >
                  <Zap />
                  Fastest
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={locked || !rows.length}
                  title="Choose a random server from all matching results across pages"
                  onClick={() =>
                    choose(rows[Math.floor(Math.random() * rows.length)])
                  }
                >
                  <Shuffle />
                  Random
                </Button>
              </div>
              <p>Click [Test latency] first before choosing Fastest</p>
            </div>
          )}
          <div className="server-table">
            {pager("above")}
            <table>
              <thead>
                <tr>
                  <th aria-label="Favorite" />
                  <th>{sortButton("location", "Location")}</th>
                  <th className="desktop-host">
                    {sortButton("hostname", "Hostname")}
                  </th>
                  <th>{sortButton("latency", "Latency")}</th>
                  <th aria-label="Connection action" />
                </tr>
              </thead>
              <tbody>
                {shown.map((r) => {
                  const favorite = favorites.includes(r.id),
                    current =
                      connected && !!r.hostname && s.hostname === r.hostname;
                  const ms = latency[r.id],
                    title = r.hostname || label(r);
                  return (
                    <tr key={r.id} className={current ? "current" : ""}>
                      <td>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-pressed={favorite}
                          aria-label={`Favorite ${title}`}
                          className={favorite ? "star active" : "star"}
                          disabled={locked}
                          onClick={() => send({ action: "favorite", id: r.id })}
                        >
                          <Star fill={favorite ? "currentColor" : "none"} />
                        </Button>
                      </td>
                      <td>
                        <div className="flex gap-3 items-center">
                          <Flag location={r} />
                          <div className="min-w-0">
                            <div className="location">
                              {places(r)[0] || r.hostname || "Unknown"}
                            </div>
                            <div className="small">
                              {places(r).slice(1).join(" · ")}
                            </div>
                            <div className="mobile-host host">{r.hostname}</div>
                          </div>
                        </div>
                      </td>
                      <td className="host desktop-host">{r.hostname || "—"}</td>
                      <td>
                        <button
                          className="ms"
                          aria-label={`Test latency for ${title}`}
                          title="Test this server"
                          disabled={locked}
                          onClick={() => send({ action: "probe", ids: [r.id] })}
                        >
                          {ms >= 0 ? (
                            <>
                              <Radio
                                size={14}
                                className={ms < 120 ? "good" : "warn"}
                              />
                              {ms} ms
                            </>
                          ) : ms === -1 ? (
                            "N/A"
                          ) : (
                            "—"
                          )}
                        </button>
                      </td>
                      <td>
                        {current ? (
                          <span className="good active-label">
                            <i />
                            Active
                          </span>
                        ) : (
                          <Button
                            variant="outline"
                            size="sm"
                            className="connect"
                            disabled={locked}
                            onClick={() => choose(r)}
                          >
                            Connect
                          </Button>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            {!rows.length && (
              <div className="empty">
                <p>
                  {servers.length
                    ? "No servers match these filters."
                    : "No servers available."}
                </p>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={servers.length ? reset : clear}
                >
                  {servers.length ? "Clear filters" : "Retry"}
                </Button>
              </div>
            )}
            {pager("below")}
          </div>
        </section>
        <footer>Server list · {state.source || "Unknown source"}</footer>
      </main>
      {history && (
        <Modal title="Activity" close={() => setHistory(false)}>
          {!sortedHistory.length && <p>No recent activity.</p>}
          {sortedHistory.map((event, i) => (
            <div className="event" key={i}>
              <time>{uptimeData(event.time)}</time>
              <p>{event.message}</p>
            </div>
          ))}
        </Modal>
      )}
      {selection && (
        <Modal title={selection.title} close={() => select(undefined)}>
          <p className="host">{selection.description}</p>
          <div className="flex gap-2 justify-end mt-6">
            <Button variant="outline" onClick={() => select(undefined)}>
              Cancel
            </Button>
            <Button
              disabled={locked}
              variant={
                selection.action.action === "disconnect" ? "danger" : "default"
              }
              onClick={() => {
                send(selection.action);
                select(undefined);
              }}
            >
              {selection.action.action === "disconnect"
                ? "Disconnect"
                : selection.action.action === "reconnect"
                  ? "Reconnect"
                  : "Connect"}
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
