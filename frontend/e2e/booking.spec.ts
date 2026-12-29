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
    await expect(
      page.getByRole("button", { name: "Book ride" }),
    ).toBeEnabled();
    await page.screenshot({ path: testInfo.outputPath("route.png") });
    await page.getByRole("button", { name: "Simulation controls" }).click();
    await expect(page.getByLabel("Number of drivers")).toBeVisible();
    await page.getByRole("button", { name: "Close controls" }).click();
    await page.getByRole("button", { name: "Clear" }).click();
    await page.getByRole("button", { name: /National Monument/ }).click();
    await page.getByRole("button", { name: /Hotel Indonesia Roundabout/ }).click();
    await expect(page.getByText("4.01 km")).toBeVisible();
    await page.getByRole("button", { name: "Book ride" }).click();
    await expect(
      page.getByText(/Finding a driver|Driver on the way|On the way to destination/),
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
