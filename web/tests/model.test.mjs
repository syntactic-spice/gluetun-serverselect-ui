import test from "node:test";
import assert from "node:assert/strict";
import {
  filterServers,
  filterOptions,
  tabIds,
  elapsed,
  fastest,
  features,
  activeCount,
  sameFilters,
  changesSelection,
} from "../src/model.ts";
const us = {
  country: "United States",
  region: "East",
  city: "Boston",
  hostname: "bos.example",
  id: "us",
};
const ca = {
  country: "Canada",
  region: "West",
  city: "Vancouver",
  hostname: "van.example",
  id: "ca",
};
const db = {
  favorites: ["ca"],
  recent: ["us", "ca"],
  latency: { us: -1, ca: 25 },
};
const visible = (
  tab = "All",
  query = "",
  location = {},
  sort = null,
  asc = true,
) => filterServers([ca, us], db, tab, query, location, sort, asc);
test("search combines terms across fields and intersects location filters", () => {
  assert.deepEqual(
    visible("All", "East BOS", { countries: ["United States"] }),
    [us],
  );
  assert.deepEqual(visible("All", "East", { countries: ["Canada"] }), []);
  assert.deepEqual(visible("Favorites"), [ca]);
  assert.deepEqual(visible("Recent"), [us, ca]);
});
test("unreachable servers sort last in either direction and never win fastest", () => {
  for (const asc of [true, false])
    assert.deepEqual(visible("All", "", {}, "latency", asc), [ca, us]);
  assert.equal(fastest([us], db.latency), undefined);
  assert.equal(fastest([us, ca], db.latency), ca);
});
test("uptime does not wrap at midnight", () => {
  assert.equal(elapsed("1970-01-01T00:00:00Z", 90061000), "25:01:01");
  assert.equal(elapsed("", 0), "—");
});

test("provider defaults combine lists, identifiers, categories, and features", () => {
  const server = {
    ...ca,
    name: "Alpha",
    number: 42,
    isp: "Example",
    categories: ["P2P", "Other"],
    free: true,
  };
  const selected = {
    cities: ["Toronto", "VANCOUVER"],
    regions: null,
    categories: ["Standard", "p2p"],
    isps: ["example"],
    names: ["alpha"],
    numbers: [42],
    hostnames: ["VAN.example"],
    free_only: true,
  };
  const matching = (filters) =>
    filterServers([server, us], db, "All", "42 alpha", filters, null, true);
  assert.deepEqual(matching(selected), [server]);
  assert.deepEqual(matching({ ...selected, numbers: [41] }), []);
  assert.deepEqual(matching({ ...selected, categories: ["standard"] }), []);
  assert.equal(activeCount(selected), 7);
  assert.equal(
    sameFilters(selected, { ...selected, regions: [], tor_only: false }),
    true,
  );
  assert.equal(sameFilters(selected, { ...selected, free_only: false }), false);
});
test("feature filters exclude unsupported servers and dedicated rows require explicit selection", () => {
  for (const [key, attr] of features) {
    const eligible = { ...ca, [attr]: true };
    assert.deepEqual(
      filterServers([eligible, us], db, "All", "", { [key]: true }, null, true),
      [eligible],
    );
  }
  const dedicated = { ...us, dedicated: true, categories: ["Dedicated IP"] };
  const rows = (filters) =>
    filterServers([dedicated], db, "All", "", filters, null, true);
  assert.deepEqual(rows({}), []);
  assert.deepEqual(rows({ categories: ["Dedicated IP"] }), [dedicated]);
  assert.deepEqual(rows({ hostnames: [us.hostname] }), [dedicated]);
});

test("automatic hostname, name, and city pins keep the active label", () => {
  const a = { ...ca, name: "A", free: true };
  const b = { ...ca, id: "b", name: "B" };
  const city = { ...ca, hostname: "" };
  assert.equal(
    changesSelection([ca], ca, {}, { hostnames: [ca.hostname] }),
    false,
  );
  assert.equal(
    changesSelection([a, b], a, {}, { hostnames: [a.hostname], names: ["A"] }),
    false,
  );
  assert.equal(
    changesSelection([city], city, {}, { cities: [ca.city] }),
    false,
  );
  assert.equal(
    changesSelection(
      [a, b],
      a,
      {},
      { hostnames: [a.hostname], free_only: true },
    ),
    true,
  );
});

test("selectors omit their own constraint and honor all other filters, search and tab", () => {
  const toronto = {
    ...ca,
    id: "on",
    city: "Toronto",
    region: "East",
    hostname: "tor.example",
    free: true,
  };
  const catalog = [ca, toronto, us];
  const available = (filters, query = "", tab = "All") => {
    const { options } = filterOptions(catalog, query, tabIds(db, tab), filters);
    return Object.fromEntries(
      options.map(({ key, values }) => [key, [...values.values()]]),
    );
  };
  const choices = available({ countries: ["Canada"], regions: ["West"] });
  assert.deepEqual(choices.regions, ["West", "East"]);
  assert.deepEqual(choices.cities, ["Vancouver"]);
  assert.deepEqual(choices.hostnames, [ca.hostname]);
  assert.deepEqual(available({ regions: ["West", "East"] }).countries, [
    "Canada",
    "United States",
  ]);
  assert.deepEqual(available({ free_only: true }).regions, ["East"]);
  assert.deepEqual(available({}, "EAST can").cities, ["Toronto"]);
  assert.deepEqual(available({}, "", "Favorites").cities, ["Vancouver"]);
  assert.deepEqual(available({}, "", "Recent").cities, ["Vancouver", "Boston"]);
  assert.deepEqual(
    available({ regions: ["West"] }, "Toronto", "Favorites").regions,
    [],
  );
});

test("empty choices retain applicable controls and stale selections remain removable", () => {
  const { options, toggles } = filterOptions(
    [{ ...us, free: true }, ca],
    "",
    null,
    { countries: ["Nowhere"], tor_only: true, names: ["Retired"] },
  );
  const choice = (key) => options.find((o) => o.key === key);
  assert.equal(choice("regions").visible, true);
  assert.equal(choice("regions").values.size, 0);
  assert.equal(choice("names").visible, true);
  assert.equal(choice("isps").visible, false);
  assert.equal(toggles.find((t) => t.key === "free_only").disabled, true);
  assert.equal(toggles.find((t) => t.key === "tor_only").disabled, false);
  assert.equal(
    toggles.some((t) => t.key === "owned_only"),
    false,
  );
});

test("dedicated servers are discoverable only by hostname or category until explicitly selected", () => {
  const dedicated = {
    ...us,
    dedicated: true,
    categories: ["Dedicated IP"],
    free: true,
  };
  const choices = (filters) => filterOptions([dedicated], "", null, filters);
  const { options, toggles } = choices({});
  assert.deepEqual(
    options.filter((o) => o.values.size).map((o) => o.key),
    ["categories", "hostnames"],
  );
  assert.equal(toggles[0].disabled, true);
  assert.equal(
    choices({ hostnames: [us.hostname] }).toggles[0].disabled,
    false,
  );
  assert.equal(
    choices({ categories: ["Dedicated IP"] }).options.find(
      (o) => o.key === "cities",
    ).values.size,
    1,
  );
});
