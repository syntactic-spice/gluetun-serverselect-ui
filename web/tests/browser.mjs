// Run against an isolated mock backend and a locally installed Chrome.
import assert from "node:assert/strict";
import { chromium } from "playwright-core";
const base = process.env.TEST_URL || "http://127.0.0.1:5173";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.setDefaultTimeout(5000);
  await page.goto(base);
  const initial = await (await page.request.get(base + "/api/state")).json();
  assert.equal(initial.mock, true, "Refusing to switch a live VPN");
  const button = (name) => page.getByRole("button", { name, exact: true });
  async function clearDefaults() {
    const filters = page.getByRole("button", { name: /^Filters ·/ });
    if (await filters.count()) {
      await filters.click();
      await button("Clear all").click();
      await button("Filters").click();
    }
  }
  await page.locator("tbody tr").first().waitFor();
  const root = page.locator("html");
  async function chooseAppearance(name) {
    await button(name).click();
    await page
      .locator('#appearance button:enabled[aria-pressed="true"]')
      .first()
      .waitFor();
  }
  await button("Appearance").click();
  const backgrounds = new Set();
  for (const mode of ["Light", "Dark"]) {
    await chooseAppearance(mode);
    for (const palette of [
      "Gruvbox",
      "Midnight",
      "Orchid",
      "Evergreen",
      "Ember",
      "Glacier",
      "Rosewater",
    ]) {
      await chooseAppearance(palette);
      assert.equal(await button(palette).getAttribute("aria-pressed"), "true");
      backgrounds.add(
        await root.evaluate((el) => getComputedStyle(el).backgroundColor),
      );
    }
  }
  assert.equal(backgrounds.size, 14);
  await chooseAppearance("System");
  const other = await browser.newPage({ colorScheme: "light" });
  await other.goto(base);
  await other
    .locator('html[data-palette="Rosewater"][data-theme="light"]')
    .waitFor();
  for (const colorScheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme });
    await page.locator('html[data-theme="' + colorScheme + '"]').waitFor();
  }
  await page.keyboard.press("Escape");
  await page.reload();
  await page.locator("tbody tr").first().waitFor();
  assert.equal(await root.getAttribute("data-palette"), "Rosewater");
  await button("Appearance").click();
  assert.equal(await button("System").getAttribute("aria-pressed"), "true");
  await chooseAppearance("Dark");
  await other.locator('html[data-theme="dark"]').waitFor();
  await other.close();
  const reset = page.getByRole("button", { name: /^Use instance default/ });
  const defaultPalette = (await reset.textContent()).match(/\((\w+)\)/)[1];
  await reset.click();
  await reset.waitFor({ state: "detached" });
  assert.equal(await root.getAttribute("data-palette"), defaultPalette);
  if (initial.themeOverride) await chooseAppearance(initial.themeOverride);
  if (initial.themeMode === "light") await chooseAppearance("Light");
  if (initial.themeMode === "system") await chooseAppearance("System");
  await page.keyboard.press("Escape");
  await clearDefaults();
  async function editLabel(value) {
    await button("Edit instance label").click();
    await page.getByRole("textbox", { name: "Instance label" }).fill(value);
    await button("Save").click();
    await page.getByRole("dialog").waitFor({ state: "detached" });
  }
  const badge = page.locator(".instance-label");
  await editLabel("Home & Office");
  await page.reload();
  await badge.waitFor();
  assert.equal(await badge.textContent(), "Home & Office");
  assert.equal(await page.title(), "Home & Office · Gluetun ServerSelect");
  await editLabel("");
  if (initial.instanceLabel) {
    assert.equal(await badge.textContent(), initial.instanceLabel);
  } else {
    assert.equal(await badge.count(), 0);
    assert.equal(await page.title(), "Gluetun ServerSelect");
  }
  if (initial.labelOverride) await editLabel(initial.labelOverride);
  const restore = page.getByRole("switch", {
    name: "Restore previous server/filters on startup",
  });
  for (const enabled of [false, true]) {
    await button("Settings").click();
    await restore.waitFor();
    assert.equal(await restore.isChecked(), enabled);
    await page
      .getByText(
        "When off, startup settings default to what is configured in the Gluetun container",
      )
      .waitFor();
    await restore.click();
    await page
      .locator(
        enabled ? "[role=switch]:not(:checked)" : "[role=switch]:checked",
      )
      .waitFor();
    await button("Close").click();
    await page.reload();
    await page.locator("tbody tr").first().waitFor();
  }
  await clearDefaults();
  async function checkRandom() {
    const count = Number(await page.locator(".count").textContent());
    await button("Random").click();
    const dialog = page.getByRole("dialog", {
      name: "Let Gluetun choose automatically using selected filters?",
    });
    await dialog.waitFor();
    assert.doesNotMatch(await dialog.innerText(), /windscribe\.example/);
    assert.ok(
      (await dialog.innerText()).includes(
        count === 1 ? "Only one server" : count + " matching servers",
      ),
    );
    await button("Cancel").click();
  }
  for (const width of [1280, 841, 768, 570, 481, 390, 360, 320]) {
    await page.setViewportSize({ width, height: 900 });
    await page.evaluate(() => document.fonts.ready);
    assert.equal(
      await page.evaluate(() => document.documentElement.scrollWidth),
      width,
    );
    if (process.env.SCREENSHOTS)
      await page.screenshot({
        path: process.env.SCREENSHOTS + "/dashboard-" + width + ".png",
      });
    assert.equal(await button("Random").count(), 0);
    assert.ok(await button("Filters").locator("svg").isVisible());
    const filters = await button("Filters").boundingBox();
    const search = await page.locator(".search").boundingBox();
    assert.equal(search.y, filters.y);
    assert.ok(search.x + search.width <= filters.x);
    if (width <= 570) {
      const disconnect = await button("Disconnect").boundingBox();
      const reconnect = await button("Reconnect").boundingBox();
      const place = await page.locator(".place").boundingBox();
      assert.ok(place.x + place.width <= disconnect.x);
      assert.equal(disconnect.x, reconnect.x);
      assert.ok(disconnect.y + disconnect.height <= reconnect.y);
    }
    await button("Filters").click();
    const fields = await page
      .locator(".filter-choice")
      .evaluateAll((nodes) =>
        nodes.map((node) => node.getBoundingClientRect().y),
      );
    if (width <= 600) {
      assert.equal(fields[0], fields[1]);
      assert.ok(fields[2] > fields[1]);
      assert.equal(fields[2], fields[3]);
    }
    const random = await button("Random").boundingBox();
    const fastest = await button("Fastest").boundingBox();
    assert.equal(random.y, fastest.y);
    assert.ok(random.x >= fastest.x + fastest.width);
    await page
      .getByText("Click [Test latency] first before choosing Fastest", {
        exact: true,
      })
      .waitFor();
    for (const control of [
      button("Random"),
      button("Filters"),
      page.locator(".search"),
    ]) {
      const style = await control.evaluate((el) => [
        getComputedStyle(el).borderLeftWidth,
        getComputedStyle(el).boxShadow,
      ]);
      assert.equal(style[0], "0px");
      assert.notEqual(style[1], "none");
    }
    assert.equal(
      await page.evaluate(() => document.documentElement.scrollWidth),
      width,
    );
    await button("Filters").click();
  }
  await button("Filters").click();
  const top = page.getByRole("navigation", {
    name: "Server pages above table",
  });
  const bottom = page.getByRole("navigation", {
    name: "Server pages below table",
  });
  await top.getByRole("button", { name: "Next page" }).click();
  for (const pager of [top, bottom]) {
    await pager.getByText(/^21–/).waitFor();
    assert.equal(
      await pager.getByRole("button", { name: "Previous page" }).isEnabled(),
      true,
    );
  }
  const latencyHint = page.getByText(
    "Click [Test latency] first before choosing Fastest",
    { exact: true },
  );
  await page.locator("tbody .ms").first().click();
  await page.locator("tbody .ms").first().filter({ hasText: /ms/ }).waitFor();
  assert.ok(await latencyHint.isVisible(), "other pages are still unmeasured");
  const [probeRequest] = await Promise.all([
    page.waitForRequest(
      (r) =>
        r.url().endsWith("/api/action") && r.postDataJSON().action === "probe",
    ),
    button("Test latency").click(),
  ]);
  assert.equal(probeRequest.postDataJSON().ids.length, 21);
  await latencyHint.waitFor({ state: "detached" });
  await checkRandom();
  await bottom.getByRole("button", { name: "Previous page" }).click();
  const city = page.getByRole("button", { name: /^City / });
  const options = page.locator("dialog .filter-options label");
  await city.click();
  // The 21-server fixture has 20 distinct cities, including the last page.
  assert.equal(await options.count(), 20);
  await button("Done").click();
  for (const pager of [top, bottom]) {
    await pager.getByText(/^1–20 of/).waitFor();
    assert.equal(
      await pager.getByRole("button", { name: "Previous page" }).isDisabled(),
      true,
    );
  }
  assert.ok(await button("Test latency").isDisabled());
  assert.equal(
    await page.locator("tbody .ms").filter({ hasText: /ms/ }).count(),
    20,
  );
  await button("Activity history").click();
  await button("Close").click();
  const row = page.locator("tbody tr").filter({ hasText: "Sydney" });
  const star = row.locator(".star");
  if ((await star.getAttribute("aria-pressed")) === "false") await star.click();
  await button("Favorites").click();
  await row.waitFor();
  const favoriteHosts = await page
    .locator("tbody .desktop-host")
    .allTextContents();
  await page.getByRole("button", { name: /^Hostname / }).click();
  assert.deepEqual(
    (await options.allTextContents()).sort(),
    favoriteHosts.sort(),
  );
  await button("Done").click();
  await checkRandom();
  await button("All servers").click();
  const region = page.getByRole("button", { name: /^Region / });
  await region.click();
  await page.getByLabel("Netherlands", { exact: true }).check();
  await page.getByLabel("Germany", { exact: true }).check();
  await button("Done").click();
  assert.equal(await page.locator("tbody tr").count(), 5);
  await page
    .locator("tbody tr.current")
    .getByText("Active", { exact: true })
    .waitFor();
  assert.equal(await button("Apply").count(), 0);
  await region.click();
  await page.getByLabel("Germany", { exact: true }).uncheck();
  await button("Done").click();
  const isp = page.getByRole("button", { name: /^ISP / });
  const streaming = page.getByLabel("Streaming only", { exact: true });
  await city.click();
  assert.deepEqual(await options.allTextContents(), ["Amsterdam", "Rotterdam"]);
  await page.getByLabel("Rotterdam", { exact: true }).check();
  await button("Done").click();
  assert.equal(await streaming.isDisabled(), true);
  await region.click();
  assert.deepEqual(await options.allTextContents(), ["Netherlands"]);
  await button("Done").click();
  await city.click();
  // A field's own selections must not prevent adding another valid choice.
  await page.getByLabel("Amsterdam", { exact: true }).check();
  await button("Done").click();
  assert.equal(await streaming.isEnabled(), true);
  await city.click();
  await button("Clear field").click();
  await button("Done").click();
  const free = page.getByLabel("Free only", { exact: true });
  await free.check();
  await isp.click();
  assert.deepEqual(await options.allTextContents(), ["Atlas"]);
  await button("Done").click();
  assert.equal(await page.locator("tbody tr").count(), 2);
  assert.equal(await page.getByLabel("Tor only").count(), 0);
  assert.equal(
    await page.getByRole("button", { name: /^Country / }).count(),
    0,
  );
  await free.uncheck();
  await isp.click();
  assert.deepEqual(await options.allTextContents(), ["Atlas", "Beacon"]);
  await button("Done").click();
  assert.equal(await page.locator("tbody tr").count(), 3);
  await checkRandom();
  await free.check();
  await button("Random").click();
  const [randomRequest] = await Promise.all([
    page.waitForRequest(
      (r) =>
        r.url().endsWith("/api/action") && r.postDataJSON().action === "random",
    ),
    page.getByRole("dialog").getByRole("button", { name: "Connect" }).click(),
  ]);
  const randomAction = randomRequest.postDataJSON();
  assert.deepEqual(randomAction.filters.regions, ["Netherlands"]);
  assert.equal(randomAction.id, undefined);
  assert.equal(randomAction.ids, undefined);
  assert.equal(randomAction.filters.hostnames?.length ?? 0, 0);
  await page.getByRole("searchbox").fill("Amsterdam");
  await region.click();
  const filterDialog = page.getByRole("dialog");
  const hint = filterDialog.getByText("Clear others to see more options");
  await hint.waitFor();
  const clearOthers = button("Clear others");
  assert.ok(
    (await clearOthers.boundingBox()).x >
      (await button("Clear field").boundingBox()).x,
  );
  await clearOthers.click();
  await hint.waitFor({ state: "detached" });
  assert.ok(await page.getByLabel("Netherlands", { exact: true }).isChecked());
  assert.ok((await options.count()) > 1);
  assert.equal(
    await filterDialog.evaluate((el) => el.scrollWidth <= el.clientWidth),
    true,
  );
  await button("Done").click();
  assert.equal(await page.getByRole("searchbox").inputValue(), "");
  assert.equal(await free.isChecked(), false);
  assert.equal(await page.locator("tbody tr").count(), 3);
  await button("Clear all").click();
  assert.equal(await page.locator("tbody tr").count(), 20);
  await page.getByRole("searchbox").fill("no such server");
  assert.equal(await button("Random").isDisabled(), true);
  await page.getByRole("searchbox").fill("Brazil");
  await city.click();
  assert.deepEqual(await options.allTextContents(), ["São Paulo"]);
  await button("Done").click();
  assert.equal(await isp.isDisabled(), true);
  await checkRandom();
  await page.getByText("197 ms", { exact: true }).waitFor();
  if (await button("Connect").count()) {
    await button("Connect").click();
    await page
      .getByRole("dialog")
      .getByText("Connect", { exact: true })
      .click();
    await page.locator(".place").filter({ hasText: "Brazil" }).waitFor();
  }
  async function checkReconnect() {
    const actions = [];
    const intercept = (route) => {
      actions.push(route.request().postDataJSON());
      return route.fulfill({ json: {} });
    };
    await page.route("**/api/action", intercept);
    const dialog = page.getByRole("dialog", { name: "Reconnect VPN?" });
    await button("Reconnect").click();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await dialog.waitFor({ state: "hidden" });
    assert.deepEqual(actions, []);
    await button("Reconnect").click();
    await Promise.all([
      page.waitForResponse("**/api/action"),
      dialog.getByRole("button", { name: "Reconnect" }).click(),
    ]);
    await dialog.waitFor({ state: "hidden" });
    assert.deepEqual(actions, [{ action: "reconnect" }]);
    await page.unroute("**/api/action", intercept);
  }
  await checkReconnect();
  const landscape = page.locator(".landscape");
  assert.equal(await landscape.getAttribute("data-scene"), "day");
  await button("Disconnect").click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Disconnect" })
    .click();
  await page.getByText("No active connection", { exact: true }).waitFor();
  assert.equal(await landscape.getAttribute("data-scene"), "dusk");
  await page.locator(".hero").getByRole("button", { name: "Connect" }).click();
  await button("Disconnect").waitFor();
  // A failed rollback must not permanently disable server selection.
  const failed = await (await page.request.get(base + "/api/state")).json();
  delete failed.labelOverride;
  delete failed.instanceLabel;
  failed.status.filters = {};
  failed.status.state = "connecting";
  failed.status.healthy = false;
  failed.status.ip = "";
  failed.busy = "";
  failed.error = "Timed out waiting for public IP";
  await page.route("**/api/state", (route) => route.fulfill({ json: failed }));
  // Hold the stream open. Closing a synthetic SSE response puts the UI offline.
  await page.route("**/api/events", () => {});
  await page.reload();
  await page.getByText("Connection unverified", { exact: true }).waitFor();
  assert.equal(await landscape.getAttribute("data-scene"), "storm");
  assert.equal(await badge.count(), 0);
  await button("Edit instance label").click();
  await button("Cancel").click();
  failed.instanceLabel = "Home & Office – London gateway";
  await page.reload();
  await page.locator("header").getByText(failed.instanceLabel).waitFor();
  assert.equal(
    await page.title(),
    `${failed.instanceLabel} · Gluetun ServerSelect`,
  );
  assert.equal(
    await page.evaluate(() => document.documentElement.scrollWidth),
    320,
  );
  await row.waitFor();
  assert.equal(await button("Reconnect").isEnabled(), true);
  await checkReconnect();
  // Reconnect returns before the state refresh unlocks server selection.
  await row
    .getByRole("button", { name: "Connect", exact: true })
    .click({ trial: true });
  // Emulate a provider with city-only selection. Live settings after a switch
  // should become defaults on reload, not replace the current browsing session.
  const cities = ["Amsterdam", "Berlin", "Zurich"].map((city, i) => ({
    city,
    country: "",
    region: "",
    hostname: "",
    id: city,
    free: i < 2,
  }));
  failed.status.filters = { cities: ["Amsterdam", "Berlin"], free_only: true };
  await page.route("**/api/servers", (route) =>
    route.fulfill({ json: cities }),
  );
  await page.reload();
  await button("Filters · 2").click();
  await page.locator("tbody tr").first().waitFor();
  assert.equal(await free.isChecked(), true);
  assert.equal(await page.locator("tbody tr").count(), 2);
  assert.equal(
    await page.getByRole("button", { name: /^Hostname / }).count(),
    0,
  );
  await button("Clear all").click();
  assert.equal(await page.locator("tbody tr").count(), 3);
  const actions = [];
  await page.route("**/api/action", (route) => {
    actions.push(route.request().postDataJSON());
    failed.status.filters = { cities: ["Zurich"] };
    failed.status.state = "connected";
    failed.activeId = "Zurich";
    return route.fulfill({ json: {} });
  });
  await page
    .locator("tbody tr")
    .filter({ hasText: "Zurich" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Connect" })
    .click();
  await page.locator("tbody tr.current").waitFor();
  assert.deepEqual(actions, [{ action: "switch", id: "Zurich", filters: {} }]);
  assert.equal(await page.locator("tbody tr").count(), 3);
  await page.reload();
  await button("Filters · 1").click();
  await page.locator("tbody tr.current").waitFor();
  assert.equal(await page.locator("tbody tr").count(), 1);
  await button("Clear all").click();
  assert.equal(await page.locator("tbody tr").count(), 3);
  await page.unroute("**/api/servers");
  await page.unroute("**/api/action");
  // Simulate a large catalog on the isolated dashboard. Keep the existing
  // mocked state and SSE routes so no action can reach a real provider.
  const large = Array.from({ length: 205 }, (_, i) => ({
    ...cities[0],
    id: String(i),
    city: i < 200 ? "Berlin" : "Zurich",
  }));
  failed.status.filters = {};
  failed.latency = {};
  failed.error = "";
  await page.route("**/api/servers", (route) => route.fulfill({ json: large }));
  const probes = [];
  await page.route("**/api/action", (route) => {
    const action = route.request().postDataJSON();
    probes.push(action);
    if (action.action === "cancel-probe") delete failed.probe;
    else if (!action.confirmed)
      return route.fulfill({
        json: { confirm: { servers: 200, probes: 190, minutes: 2 } },
      });
    else failed.probe = { done: 12, total: 200 };
    return route.fulfill({ json: {} });
  });
  await page.reload();
  await page.locator("tbody tr").first().waitFor();
  await page.getByRole("searchbox").fill("Berlin");
  await button("Test latency").click();
  await page
    .getByText(
      "Probing 200 filtered servers can take up to 2 minutes. Add filters to reduce the count.",
    )
    .waitFor();
  await button("Cancel").click();
  assert.equal(probes.length, 1);
  assert.deepEqual(
    probes[0].ids,
    large.slice(0, 200).map((r) => r.id),
  );
  await button("Test latency").click();
  await button("Probe anyway").click();
  await page.getByText("Probing 12 of 200").waitFor();
  assert.deepEqual(probes[2], { ...probes[0], confirmed: 190 });
  assert.ok(await button("Reconnect").isEnabled());
  assert.ok(await button("Test latency").isDisabled());
  assert.equal(
    await page.evaluate(() => document.documentElement.scrollWidth),
    320,
  );
  await button("Cancel").click();
  await page.getByRole("progressbar").waitFor({ state: "detached" });
  assert.deepEqual(probes[3], { action: "cancel-probe" });
  await page.unroute("**/api/action");
  await page.unroute("**/api/servers");
  await page.unroute("**/api/events");
  await page.unroute("**/api/state");
  await page.route("**/api/events", (route) => route.abort());
  await page.reload();
  await page.getByText("Dashboard connection lost. Reconnecting…").waitFor();
  async function refreshFromNotice() {
    assert.equal(
      await page.evaluate(() => document.documentElement.scrollWidth),
      320,
    );
    await Promise.all([
      page.waitForEvent("domcontentloaded"),
      button("Refresh page").click(),
    ]);
  }
  await page.route("**/api/state", (route) => route.abort());
  await refreshFromNotice();
  await page.getByText("Unable to reach the dashboard. Retrying…").waitFor();
  await page.unroute("**/api/events");
  await page.unroute("**/api/state");
  await refreshFromNotice();
  await page.locator("tbody tr").first().waitFor();
  await clearDefaults();
  await row.waitFor();
  assert.equal(await button("Refresh page").count(), 0);
  assert.deepEqual(errors, []);
  console.log("Passed desktop and mobile mock dashboard checks");
} finally {
  await browser.close();
}
