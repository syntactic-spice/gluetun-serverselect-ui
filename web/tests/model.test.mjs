import test from "node:test";
import assert from "node:assert/strict";
import { filterServers, elapsed, fastest } from "../src/model.ts";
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
  assert.deepEqual(visible("All", "East BOS", { country: "United States" }), [
    us,
  ]);
  assert.deepEqual(visible("All", "East", { country: "Canada" }), []);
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
