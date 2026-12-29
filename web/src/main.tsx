import { useEffect, useState } from "react";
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
  ListRestart,
  LoaderCircle,
  Pencil,
  Power,
  Radio,
  RefreshCw,
  RotateCw,
  Search,
  Settings,
  ShieldCheck,
  ShieldOff,
  Shuffle,
  SlidersHorizontal,
  Star,
  Zap,
} from "lucide-react";
import countries from "i18n-iso-countries";
import en from "i18n-iso-countries/langs/en.json";
import { Button } from "./components/ui/button";
import { Appearance } from "./Appearance";
import { Modal } from "./Modal";
import { ServerFilters } from "./ServerFilters";
import { Landscape } from "./Landscape";
import {
  activeCount,
  serverTitle,
  type Field,
  type Filters,
  elapsed,
  fastest,
  filterServers,
  tabIds,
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
const pageSize = 20;
const progress: Record<string, string> = {
  switch: "Switching server…",
  random: "Switching server…",
  restore: "Restoring server…",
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
  const {
    state,
    session,
    servers,
    error,
    catalogError,
    offline,
    pending,
    send,
    clear,
  } = useDashboard();
  const instanceLabel = state?.labelOverride || state?.instanceLabel;
  const [labelDraft, setLabelDraft] = useState<string>();
  useEffect(() => {
    document.title = instanceLabel
      ? `${instanceLabel} · Gluetun ServerSelect`
      : "Gluetun ServerSelect";
  }, [instanceLabel]);
  const [tab, setTab] = useState<Filter>("All");
  const [query, setQuery] = useState("");
  // Capture defaults once. Polls and switches can change Gluetun's selected
  // hostname or city without changing the list the user is browsing.
  const [defaultsFor, setDefaultsFor] = useState("");
  const [criteria, setCriteria] = useState<Filters>({});
  const [filters, setFilters] = useState(false);
  const [sort, setSort] = useState<Sort | null>(null);
  const [asc, setAsc] = useState(true);
  const [page, setPage] = useState(0);
  const [settings, setSettings] = useState(false);
  const [history, setHistory] = useState(false);
  const [selection, select] = useState<{
    action: Action;
    title: string;
    description: string;
  }>();
  useEffect(() => setPage(0), [tab, query, criteria, sort, asc]);
  if (
    state?.status.provider &&
    state.status.protocol &&
    state.busy !== "restore" &&
    defaultsFor !== session
  ) {
    setDefaultsFor(session);
    setCriteria(state.browse ?? state.status.filters ?? {});
    setQuery("");
    setTab("All");
    select(undefined);
  }
  const header = (
    <header>
      <div className="wrap flex items-center justify-between gap-2">
        <div className="brand flex min-w-0 gap-2.5 items-center">
          <img width="33" height="37" src="/mark.svg" alt="" />
          <div className="flex min-w-0 items-center gap-2 max-[571px]:flex-col max-[571px]:items-start max-[571px]:gap-0.5">
            <div className="shrink-0">
              Gluetun <span>ServerSelect</span>
            </div>
            {instanceLabel && (
              <div className="instance-label truncate" title={instanceLabel}>
                {instanceLabel}
              </div>
            )}
          </div>
          <Button
            variant="ghost"
            size="icon"
            className="size-8 text-(--muted)"
            aria-label="Edit instance label"
            title="Edit instance label"
            disabled={!state || pending}
            onClick={() => setLabelDraft(state?.labelOverride ?? "")}
          >
            <Pencil />
          </Button>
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
            aria-label="Settings"
            title="Settings"
            disabled={!state}
            onClick={() => setSettings(true)}
          >
            <Settings />
          </Button>
          <Appearance
            state={state}
            disabled={!state || pending || !!state.busy || offline}
            send={send}
          />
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
  const rows = filterServers(servers, state, tab, query, criteria, sort, asc);
  const best = fastest(rows, latency);
  const needsProbe = rows.some((row) => !(latency[row.id] >= 0));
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
  async function testLatency(action: Extract<Action, { action: "probe" }>) {
    const estimate = await send(action);
    if (!estimate) return;
    const { servers, probes, minutes } = estimate;
    select({
      action: { ...action, confirmed: probes },
      title: "Test latency?",
      description: `Probing ${servers.toLocaleString()} filtered servers can take up to ${minutes} ${minutes === 1 ? "minute" : "minutes"}. Add filters to reduce the count.`,
    });
  }
  function choose(item: Server) {
    select({
      action: { action: "switch", id: item.id, filters: criteria },
      title: "Connect to " + (label(item) || item.hostname) + "?",
      description: serverTitle(item) || "Choose a server in this city.",
    });
  }
  function confirmReconnect() {
    select({
      title: "Reconnect VPN?",
      description: "Restarting the VPN may interrupt active connections.",
      action: { action: "reconnect" },
    });
  }
  function clearFilters(keep?: Field) {
    setCriteria(keep ? { [keep]: criteria[keep] } : {});
    setQuery("");
    setTab("All");
  }
  const activeFilters = activeCount(criteria);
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
                disabled={locked || s.provider === "custom"}
                onClick={() => send({ action: "refresh" })}
              >
                <RefreshCw />
                <span className="hide-mobile">Refresh</span>
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={locked || !!state.probe || !needsProbe}
                title="Test missing latency results across all matching pages"
                onClick={() =>
                  testLatency({ action: "probe", ids: rows.map((r) => r.id) })
                }
              >
                <Activity />
                Test latency
              </Button>
            </div>
          </div>
          {state.probe && (
            <div className="flex flex-wrap items-center gap-3 mb-3 text-sm">
              <span role="status">
                Probing {state.probe.done.toLocaleString()} of{" "}
                {state.probe.total.toLocaleString()}
              </span>
              <progress
                aria-label="Latency test progress"
                className="min-w-12 w-12 flex-1 accent-accent"
                max={state.probe.total}
                value={state.probe.done}
              />
              <Button
                size="sm"
                variant="outline"
                disabled={pending || offline}
                onClick={() => send({ action: "cancel-probe" })}
              >
                Cancel
              </Button>
            </div>
          )}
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
              disabled={s.provider === "custom"}
              aria-expanded={filters && s.provider !== "custom"}
              onClick={() => setFilters(!filters)}
            >
              <SlidersHorizontal />
              Filters{activeFilters ? " · " + activeFilters : ""}
            </Button>
          </div>
          {filters && s.provider !== "custom" && (
            <div className="filters">
              <ServerFilters
                key={defaultsFor}
                servers={servers}
                search={query}
                ids={tabIds(state, tab)}
                value={criteria}
                onChange={setCriteria}
                onClear={clearFilters}
              />
              <div className="filter-actions">
                <Button
                  size="sm"
                  title="Clear all filters, search and tab selection"
                  onClick={() => clearFilters()}
                >
                  <ListRestart />
                  Clear all
                </Button>
                <Button
                  className="ml-auto"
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
                  title="Let Gluetun pick from all matching servers on each connection"
                  onClick={() =>
                    select({
                      action: {
                        action: "random",
                        filters: criteria,
                        ids:
                          tab !== "All" || query.trim()
                            ? rows.map((row) => row.id)
                            : undefined,
                      },
                      title:
                        "Let Gluetun choose automatically using selected filters?",
                      description:
                        rows.length === 1
                          ? "Only one server matches the current filters. Gluetun will use it on each connection."
                          : `Gluetun will choose from ${rows.length.toLocaleString()} matching servers now and on each reconnect.`,
                    })
                  }
                >
                  <Shuffle />
                  Random
                </Button>
              </div>
              {needsProbe && (
                <p>Click [Test latency] first before choosing Fastest</p>
              )}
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
                    current = connected && state.activeId === r.id;
                  const ms = latency[r.id],
                    title = serverTitle(r) || label(r);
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
                            <div className="mobile-host host">
                              {serverTitle(r)}
                            </div>
                          </div>
                        </div>
                      </td>
                      <td className="host desktop-host">
                        {serverTitle(r) || "—"}
                      </td>
                      <td>
                        <button
                          className="ms"
                          aria-label={`Test latency for ${title}`}
                          title="Retest this server"
                          disabled={locked || !!state.probe}
                          onClick={() =>
                            testLatency({
                              action: "probe",
                              ids: [r.id],
                              force: true,
                            })
                          }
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
            {!rows.length && s.provider === "custom" ? (
              <div className="empty">
                Custom VPN configurations have no server catalog.
              </div>
            ) : (
              !rows.length && (
                <div className="empty">
                  <p>
                    {servers.length
                      ? "No servers match these filters."
                      : "No servers available."}
                  </p>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={servers.length ? () => clearFilters() : clear}
                  >
                    {servers.length ? "Clear filters" : "Retry"}
                  </Button>
                </div>
              )
            )}
            {pager("below")}
          </div>
        </section>
        <footer>Server list · {state.source || "Unknown source"}</footer>
      </main>
      {labelDraft !== undefined && (
        <Modal
          title="Edit instance label"
          close={() => setLabelDraft(undefined)}
        >
          <form
            onSubmit={(event) => {
              event.preventDefault();
              send({ action: "settings", labelOverride: labelDraft }, () =>
                setLabelDraft(undefined),
              );
            }}
          >
            <label className="search">
              <input
                autoFocus
                aria-label="Instance label"
                aria-describedby="label-help"
                placeholder={state.instanceLabel || "e.g. Home VPN"}
                maxLength={64}
                value={labelDraft}
                disabled={pending}
                onChange={(event) => setLabelDraft(event.target.value)}
              />
            </label>
            <p id="label-help" className="mt-2 text-sm text-(--muted)">
              Applies to everyone using this instance.{" "}
              {state.instanceLabel
                ? `Leave blank to restore “${state.instanceLabel}”.`
                : "Leave blank to hide the label."}
            </p>
            {error && (
              <p role="alert" className="mt-3 text-sm text-danger">
                {error}
              </p>
            )}
            <div className="flex gap-2 justify-end mt-6">
              <Button
                variant="outline"
                onClick={() => setLabelDraft(undefined)}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={pending || !!busy || offline}>
                Save
              </Button>
            </div>
          </form>
        </Modal>
      )}
      {settings && (
        <Modal title="Settings" close={() => setSettings(false)}>
          <label className="flex items-center justify-between gap-4 font-bold text-sm">
            Restore previous server/filters on startup
            <input
              type="checkbox"
              role="switch"
              className="restore-switch"
              aria-describedby="restore-help"
              checked={state.restoreOnStartup}
              disabled={pending || !!busy || offline}
              onChange={(e) =>
                send({ action: "settings", restoreOnStartup: e.target.checked })
              }
            />
          </label>
          <p id="restore-help" className="mt-2 text-sm text-(--muted)">
            When off, startup settings default to what is configured in the
            Gluetun container
          </p>
          {error && (
            <p role="alert" className="mt-3 text-sm text-danger">
              {error}
            </p>
          )}
        </Modal>
      )}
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
          <p
            className={
              selection.action.action === "switch" ? "host" : "text-sm"
            }
          >
            {selection.description}
          </p>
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
                if (selection.action.action === "probe")
                  testLatency(selection.action);
                else send(selection.action);
                select(undefined);
              }}
            >
              {selection.action.action === "probe"
                ? "Probe anyway"
                : selection.action.action === "disconnect"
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
