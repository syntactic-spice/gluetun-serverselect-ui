export interface Location {
  country: string;
  region: string;
  city: string;
}
export const fields = [
  ["countries", "country", "Country"],
  ["regions", "region", "Region"],
  ["cities", "city", "City"],
  ["isps", "isp", "ISP"],
  ["categories", "categories", "Category"],
  ["hostnames", "hostname", "Hostname"],
  ["names", "name", "Server name"],
  ["numbers", "number", "Server number"],
] as const;
export const features = [
  ["free_only", "free", "Free only"],
  ["owned_only", "owned", "Owned only"],
  ["stream_only", "stream", "Streaming only"],
  ["port_forward_only", "port_forward", "Port forwarding only"],
  ["secure_core_only", "secure_core", "Secure Core only"],
  ["tor_only", "tor", "Tor only"],
  ["multi_hop_only", "multihop", "Multi-hop only"],
  ["premium_only", "premium", "Premium only"],
] as const;
export type Field = (typeof fields)[number][0];
export type Filters = {
  [K in Field]?: (K extends "numbers" ? number[] : string[]) | null;
} & Partial<Record<(typeof features)[number][0], boolean>>;

export interface Server
  extends Location, Partial<Record<(typeof features)[number][1], boolean>> {
  name?: string;
  isp?: string;
  number?: number;
  categories?: string[] | null;
  dedicated?: boolean;
  id: string;
  hostname: string;
}
export interface State {
  probe?: { done: number; total: number };
  activeId?: string;
  catalogRevision?: number;
  catalogSession?: number;
  status: Location & {
    filters?: Filters;
    provider: string;
    protocol: string;
    state: string;
    ip: string;
    hostname: string;
    port: number;
    healthy: boolean;
  };
  since: string;
  busy: string;
  error: string;
  source: string;
  mock: boolean;
  favorites: string[];
  recent: string[];
  history: { time: string; message: string }[];
  latency: Record<string, number>;
  auth: string;
}
export function normalize(s: State): State {
  return {
    ...s,
    favorites: s.favorites ?? [],
    recent: s.recent ?? [],
    history: s.history ?? [],
    latency: s.latency ?? {},
  };
}
export type Sort = "location" | "hostname" | "latency";
export type Filter = "All" | "Favorites" | "Recent";
export function activeCount(filters: Filters) {
  return (
    fields.filter(([key]) => filters[key]?.length).length +
    features.filter(([key]) => filters[key]).length
  );
}

export function sameFilters(a: Filters, b: Filters) {
  return (
    features.every(([key]) => !!a[key] === !!b[key]) &&
    fields.every(
      ([key]) =>
        (a[key] ?? []).join("\0").toLowerCase() ===
        (b[key] ?? []).join("\0").toLowerCase(),
    )
  );
}

// Compare against the selectors Gluetun needs for this row. In particular,
// a switch can pin a hostname (or a city) without changing the user's filters.
export function changesSelection(
  servers: Server[],
  row: Server,
  criteria: Filters,
  applied: Filters,
) {
  if (sameFilters(criteria, applied)) return false;
  const target = { ...criteria };
  if (row.hostname) target.hostnames = [row.hostname];
  else target.cities = [row.city];
  const candidates = servers.filter(matches(target));
  if (candidates.length > 1) {
    if (row.name) target.names = [row.name];
    if (row.number) target.numbers = [row.number];
    if (candidates.filter(matches(target)).length > 1) {
      if (row.city) target.cities = [row.city];
      if (row.region) target.regions = [row.region];
      if (row.country) target.countries = [row.country];
    }
  }
  return !sameFilters(target, applied);
}

export function serverTitle(s: Server) {
  return [s.hostname, s.name, s.number && "#" + s.number]
    .filter(Boolean)
    .join(" · ");
}

function matches(filters: Filters, except?: Field) {
  // Compile multi-value defaults once per query, even on large catalogs.
  const lists = fields.flatMap(([key, attr]) => {
    const entries = filters[key];
    if (key === except || !entries?.length) return [];
    const allowed = new Set(entries.map((v) => String(v).toLowerCase()));
    return [
      (s: Server) =>
        attr === "categories"
          ? s.categories?.some((c) => allowed.has(c.toLowerCase()))
          : allowed.has(String(s[attr] ?? "").toLowerCase()),
    ];
  });
  const flags = features.filter(([key]) => filters[key]);
  return (s: Server) =>
    (!s.dedicated ||
      except === "categories" ||
      except === "hostnames" ||
      !!filters.categories?.length ||
      !!filters.hostnames?.length) &&
    flags.every(([, attr]) => s[attr]) &&
    lists.every((test) => test(s));
}

export function tabIds(
  state: Pick<State, "favorites" | "recent">,
  tab: Filter,
) {
  return tab === "All"
    ? null
    : tab === "Favorites"
      ? state.favorites
      : state.recent;
}

function inScope(q: string, ids: string[] | null) {
  const query = q.trim().toLowerCase().split(/\s+/);
  const allowed = ids && new Set(ids);
  return (s: Server) => {
    if (allowed && !allowed.has(s.id)) return false;
    if (!query[0]) return true;
    const text = [
      s.country,
      s.region,
      s.city,
      s.hostname,
      s.name,
      s.number,
      s.isp,
      ...(s.categories ?? []),
    ]
      .join(" ")
      .toLowerCase();
    return query.every((word) => text.includes(word));
  };
}

// The catalog determines which controls exist. Search and the current tab
// always apply, but each selector offers alternatives to its own selections.
export function filterOptions(
  servers: Server[],
  q: string,
  ids: string[] | null,
  filters: Filters,
) {
  const scoped = ids || q.trim() ? servers.filter(inScope(q, ids)) : servers;
  const rows = scoped.filter(matches(filters));
  const options = fields.map(([key, attr, label]) => {
    const values = new Map<string, string>();
    // A dedicated server can become eligible by explicitly choosing its
    // category or hostname even when it is absent from the current results.
    const candidates =
      filters[key]?.length || key === "categories" || key === "hostnames"
        ? scoped.filter(matches(filters, key))
        : rows;
    for (const server of candidates) {
      const entry = server[attr];
      if (!entry) continue;
      for (const item of Array.isArray(entry) ? entry : [entry])
        values.set(String(item).toLowerCase(), String(item));
    }
    const visible =
      values.size > 0 ||
      !!filters[key]?.length ||
      servers.some((s) =>
        attr === "categories" ? s.categories?.length : s[attr],
      );
    return { key, attr, label, values, visible };
  });
  const toggles = features
    .filter(([key, attr]) => filters[key] || servers.some((s) => s[attr]))
    .map(([key, attr, label]) => ({
      key,
      label,
      disabled: !filters[key] && !rows.some((s) => s[attr]),
    }));
  return { options, toggles };
}

// Compare distinct choices, not row counts. Removing a constraint can add
// servers without adding any new values to the field being edited.
export function hasMoreOptions(
  servers: Server[],
  field: ReturnType<typeof filterOptions>["options"][number],
) {
  const eligible = matches({}, field.key);
  return servers.some((server) => {
    if (!eligible(server)) return false;
    const entry = server[field.attr];
    if (!entry) return false;
    return (Array.isArray(entry) ? entry : [entry]).some(
      (item) => !field.values.has(String(item).toLowerCase()),
    );
  });
}

export function filterServers(
  servers: Server[],
  state: Pick<State, "favorites" | "recent" | "latency">,
  tab: Filter,
  q: string,
  filters: Filters,
  sort: Sort | null,
  ascending: boolean,
) {
  const scope = inScope(q, tabIds(state, tab));
  const accept = matches(filters);
  const filtered = servers.filter((s) => scope(s) && accept(s));
  return filtered.sort((a, b) => {
    if (!sort && tab === "Recent")
      return state.recent.indexOf(a.id) - state.recent.indexOf(b.id);
    let d = 0;
    if (sort === "latency") {
      const x = state.latency[a.id],
        y = state.latency[b.id];
      if (!(x >= 0) || !(y >= 0)) return Number(y >= 0) - Number(x >= 0);
      d = x - y;
    } else if (sort === "hostname") d = a.hostname.localeCompare(b.hostname);
    else
      d =
        a.country.localeCompare(b.country) ||
        a.region.localeCompare(b.region) ||
        a.city.localeCompare(b.city) ||
        a.hostname.localeCompare(b.hostname);
    return ascending ? d : -d;
  });
}
export function fastest(rows: Server[], cache: State["latency"]) {
  return rows
    .filter((s) => cache[s.id] >= 0)
    .sort((a, b) => cache[a.id] - cache[b.id])[0];
}
export function elapsed(since: string, now: number) {
  const start = Date.parse(since);
  if (!Number.isFinite(start)) return "—";
  const seconds = Math.max(0, Math.floor((now - start) / 1000));
  return [
    Math.floor(seconds / 3600),
    Math.floor(seconds / 60) % 60,
    seconds % 60,
  ]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
}
