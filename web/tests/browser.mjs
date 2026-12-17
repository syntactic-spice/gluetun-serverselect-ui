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
  assert.equal(
    (await (await page.request.get(base + "/api/state")).json()).mock,
    true,
    "Refusing to switch a live VPN",
  );
  const button = (name) => page.getByRole("button", { name, exact: true });
  await page.locator("tbody tr").first().waitFor();
  for (const width of [1280, 768, 390, 320]) {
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
    await button("Filters").click();
    assert.equal(
      await page.evaluate(() => document.documentElement.scrollWidth),
      width,
    );
    await button("Filters").click();
  }
  await button("Use light theme").click();
  await button("Use dark theme").click();
  await button("Activity history").click();
  await button("Close").click();
  const row = page.locator("tbody tr").filter({ hasText: "Sydney" });
  const star = row.locator(".star");
  if ((await star.getAttribute("aria-pressed")) === "false") await star.click();
  await button("Favorites").click();
  await row.waitFor();
  await button("All servers").click();
  await page.getByRole("searchbox").fill("Brazil");
  await button("Test latency").click();
  await page.getByText("197 ms", { exact: true }).waitFor();
  if (await button("Connect").count()) {
    await button("Connect").click();
    await page
      .getByRole("dialog")
      .getByText("Connect", { exact: true })
      .click();
    await page.locator(".place").filter({ hasText: "Brazil" }).waitFor();
  }
  // A failed rollback must not permanently disable server selection.
  const failed = await (await page.request.get(base + "/api/state")).json();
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
  await row.waitFor();
  assert.equal(await button("Reconnect").isEnabled(), true);
  assert.equal(
    await row.getByRole("button", { name: "Connect", exact: true }).isEnabled(),
    true,
  );
  assert.deepEqual(errors, []);
  console.log("Passed desktop and mobile mock dashboard checks");
} finally {
  await browser.close();
}
