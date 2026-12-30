import { test, expect } from "@playwright/test";

// Browser tests use local synthetic tiles. No requests to public tile servers.
test.beforeEach(async ({ page }) => {
  await page.route("https://tile.openstreetmap.org/**", (r) =>
    r.fulfill({
      contentType: "image/svg+xml",
      body: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256"><rect width="256" height="256" fill="#e6ece3"/><path d="M0 160H256M50 0V256M195 0V256M0 220L256 15" stroke="white" stroke-width="6"/></svg>',
    }),
  );
});

for (const [width, height] of [
  [1366, 768],
  [390, 844],
]) {
  test("Jakarta booking " + width, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height });
    await page.goto("/");
    await expect(page.getByText("Connected", { exact: true })).toBeVisible({
      timeout: 12000,
    });
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    const map = page.locator(".leaflet-container");
    await expect(map.getByText("© OpenStreetMap contributors")).toBeVisible();
    await expect(page.locator(".vehicle").first()).toBeVisible({
      timeout: 10000,
    });
    expect(await page.locator("body").evaluate((b) => b.scrollWidth)).toBe(
      width,
    );
    await page.screenshot({ path: testInfo.outputPath("booking.png") });
    const box = await map.boundingBox();
    if (!box) throw new Error("Map not visible");
    // Pick two unobstructed points, avoiding any moving markers.
    for (const ratio of [0.37, 0.63]) {
      const x = Math.round(box.width * ratio);
      let y = Math.round(box.height * ratio);
      for (let i = 0; i < 6; i++) {
        const free = await page.evaluate(
          ([x, y]) =>
            !document
              .elementFromPoint(x, y)
              ?.closest(".leaflet-marker-icon,button"),
          [box.x + x, box.y + y],
        );
        if (free) break;
        y += 10;
      }
      await map.click({ position: { x, y } });
    }
    await expect(page.getByText("Trip details")).toBeVisible();
    await expect(page.getByText("Driving route via OSRM")).toBeVisible();
    await expect(page.getByRole("button", { name: "Book ride" })).toBeEnabled();
    await expect(page.locator(".quote-total")).toBeInViewport();
    await expect(page.locator(".fare dt").last()).toBeInViewport();
    await page.screenshot({ path: testInfo.outputPath("route.png") });
    await page.getByRole("button", { name: "Simulation controls" }).click();
    await expect(page.getByLabel("Number of drivers")).toBeVisible();
    await page.getByRole("button", { name: "Close controls" }).click();
    await page.getByRole("button", { name: "Clear" }).click();
    const offered = page.waitForResponse((r) => r.url().endsWith("/quotes"));
    await page.getByRole("button", { name: /National Monument/ }).click();
    await page
      .getByRole("button", { name: /Hotel Indonesia Roundabout/ })
      .click();
    await expect(page.getByText("4.01 km")).toBeVisible();
    const quote = await (await offered).json();
    await expect(page.getByText("Fare breakdown")).toBeVisible();
    await expect(page.getByText(/Fare locked/)).toBeVisible();
    await expect(page.locator(".quote-total strong")).toHaveText(
      "Rp " + quote.fare.total_idr.toLocaleString("en-US"),
    );
    const booked = page.waitForResponse((r) => r.url().endsWith("/orders"));
    await page.getByRole("button", { name: "Book ride" }).click();
    const response = await booked;
    expect(response.status()).toBe(201);
    expect(response.request().postDataJSON()).toEqual({
      quote_id: quote.quote_id,
    });
    expect((await response.json()).fare_idr).toBe(quote.fare.total_idr);
    await expect(
      page.getByText(
        /Finding a driver|Driver on the way|On the way to destination/,
      ),
    ).toBeVisible();
    await expect(
      page.getByText(/Driver on the way|On the way to destination/),
    ).toBeVisible({ timeout: 15000 });
    await page.screenshot({ path: testInfo.outputPath("matched.png") });
    await page.context().setOffline(true);
    await expect(page.getByText("Reconnecting")).toBeVisible({
      timeout: 8000,
    });
    await page.context().setOffline(false);
    await expect(page.getByText("Connected", { exact: true })).toBeVisible({
      timeout: 15000,
    });
    expect(await page.locator(".vehicle").count()).toBe(
      (await (await page.request.get("/api/simulation")).json()).driver_count,
    );
  });
}

// Run only against a dedicated READY session. This scenario creates 30 orders.
if (process.env.LAB_SPIKE_TEST === "1") {
  test("Demand spike and fare expiry", async ({ page }, testInfo) => {
    test.setTimeout(135000);
    const initial = await (await page.request.get("/api/simulation")).json();
    expect(initial.state).toBe("READY");
    await page.goto("/");
    const button = (name: string) => page.getByRole("button", { name });
    await button("Simulation controls").click();
    await page.getByLabel("Number of drivers").fill("1");
    await page.getByLabel("Auto orders per minute").fill("0");
    await page
      .locator(".settings")
      .getByRole("button", { name: "Start simulation" })
      .click();
    await expect(page.locator(".vehicle")).toHaveCount(1, { timeout: 15000 });
    await button("National Monument").click();
    const offered = page.waitForResponse((r) => r.url().endsWith("/quotes"));
    await button("Hotel Indonesia Roundabout").click();
    const quote = await (await offered).json();
    expect(quote.fare.surge_bps).toBe(10000);
    const total = page.locator(".quote-total strong");
    const original = await total.innerText();
    await button("Simulation controls").click();
    const triggered = page.waitForResponse((r) =>
      r.url().endsWith("/simulation/spikes"),
    );
    await button("Trigger demand spike").click();
    expect((await triggered).status()).toBe(202);
    const label = page.locator(".surge-label").first();
    await expect(label).toBeVisible({ timeout: 35000 });
    await expect(label).toHaveText(/[12]\.\d+×/);
    await expect(total).toHaveText(original);
    await page.screenshot({ path: testInfo.outputPath("surge.png") });
    await expect(button("Refresh fare")).toBeVisible({ timeout: 65000 });
    await expect(button("Book ride")).toHaveCount(0);
    const refreshed = page.waitForResponse((r) => r.url().endsWith("/quotes"));
    await button("Refresh fare").click();
    const next = await (await refreshed).json();
    expect(next.quote_id).not.toBe(quote.quote_id);
    expect(next.fare.surge_bps).toBeGreaterThan(10000);
    expect(next.fare.surge_bps).toBeLessThanOrEqual(25000);
    expect(next.fare.total_idr).toBeGreaterThan(quote.fare.total_idr);
    await expect(total).not.toHaveText(original);
    await expect(button("Book ride")).toBeEnabled();
    const orders = await (await page.request.get("/api/orders")).json();
    expect(orders).toHaveLength(30);
    console.log(
      "Surge",
      next.fare.surge_bps,
      "bps, old and new totals",
      original,
      await total.innerText(),
    );
  });
}

test("Keep pickup while waiting for the first snapshot", async ({ page }) => {
  let connect!: () => void;
  const ready = new Promise<void>((resolve) => {
    connect = resolve;
  });
  await page.route("**/api/events", async (route) => {
    await ready;
    await route.continue();
  });
  await page.goto("/");
  await expect(page.locator(".leaflet-container")).toBeVisible();
  await page.getByRole("button", { name: /National Monument/ }).click();
  const pickup = page.getByRole("button", { name: /Pickup National Monument/ });
  await expect(pickup).toBeVisible();
  connect();
  await expect(page.getByText("Connected", { exact: true })).toBeVisible({
    timeout: 12000,
  });
  await expect(pickup).toBeVisible();
});

test("Trip receipt and notifications", async ({ page }, testInfo) => {
  test.setTimeout(180000);
  await page.goto("/");
  await expect(page.getByText("Connected", { exact: true })).toBeVisible({
    timeout: 12000,
  });
  await page.getByRole("button", { name: /National Monument/ }).click();
  const offered = page.waitForResponse((r) => r.url().endsWith("/quotes"));
  await page
    .getByRole("button", { name: /Hotel Indonesia Roundabout/ })
    .click();
  const quote = await (await offered).json();
  await page.getByRole("button", { name: "Book ride" }).click();
  await expect(page.getByText("Trip completed", { exact: true })).toBeVisible({
    timeout: 150000,
  });
  const updates = page.locator(".trip-updates");
  const expected = [
    "Request received",
    "Driver assigned",
    "Passenger picked up",
    "Drop-off confirmed",
  ];
  if (process.env.LAB_FAIL_FIRST === "1") {
    const retry = updates.getByRole("button", { name: "Retry payment" });
    await expect(retry).toBeEnabled({ timeout: 10000 });
    const attempt = page.waitForRequest((r) => r.url().endsWith("/payments"));
    await retry.click();
    expect((await attempt).headers()["idempotency-key"]).toMatch(
      /^retry:[a-f0-9-]{36}$/,
    );
    expected.push("Payment declined");
  }
  expected.push("Payment confirmed");
  await expect(
    updates.getByText(
      "Paid · Rp " + quote.fare.total_idr.toLocaleString("en-US"),
    ),
  ).toBeVisible({ timeout: 10000 });
  await updates.locator("summary").click();
  await expect(updates.locator("li span")).toHaveText(expected, {
    timeout: 10000,
  });
  await page.screenshot({ path: testInfo.outputPath("receipt.png") });
});
