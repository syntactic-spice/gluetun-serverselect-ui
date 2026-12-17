export interface Location {
  country: string;
  region: string;
  city: string;
}
export interface Server extends Location {
  id: string;
  hostname: string;
}
export interface State {
  status: Location & {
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
export function filterServers(
  servers: Server[],
  state: Pick<State, "favorites" | "recent" | "latency">,
  tab: Filter,
  q: string,
  location: Location,
  sort: Sort | null,
  ascending: boolean,
) {
  const query = q.trim().toLowerCase().split(/\s+/);
  const ids =
    tab === "All" ? null : tab === "Favorites" ? state.favorites : state.recent;
  const filtered = servers.filter((s) => {
    if (ids && !ids.includes(s.id)) return false;
    if (
      (location.country && location.country !== s.country) ||
      (location.region && location.region !== s.region) ||
      (location.city && location.city !== s.city)
    )
      return false;
    const text = [s.country, s.region, s.city, s.hostname]
      .join(" ")
      .toLowerCase();
    return query.every((word) => text.includes(word));
  });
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
