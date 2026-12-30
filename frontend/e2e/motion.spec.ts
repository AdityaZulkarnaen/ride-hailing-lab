import { expect, test } from "@playwright/test";

// Two cars start at the same point. One stays there as a geographic reference.
// Drive the normal SSE listener with known observation times, without moving
// the real fleet or depending on the position of a particular road.
test.beforeEach(async ({ page }) => {
  await page.route("https://tile.openstreetmap.org/**", (route) =>
    route.fulfill({
      contentType: "image/svg+xml",
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256"/>',
    }),
  );
  await page.addInitScript(() => {
    class Stream extends EventTarget {
      seq = 0;
      send = (e?: Event) => {
        const offset = (e as CustomEvent<number> | undefined)?.detail ?? 0;
        const seq = ++this.seq;
        const data = JSON.stringify({
          seq,
          run_id: "motion",
          surge_cells: [],
          orders: [],
          simulation: {
            run_id: "motion",
            state: "RUNNING",
            driver_count: 2,
            orders_per_minute: 0,
          },
          drivers: ["fixed", "moving"].map((id, i) => ({
            id,
            display_name: id,
            available: true,
            location: {
              lat: -6.188,
              lon: 106.831 + i * offset,
              observed_at: new Date(seq * 1000).toISOString(),
            },
          })),
        });
        this.dispatchEvent(
          new MessageEvent(seq === 1 ? "snapshot" : "update", { data }),
        );
      };
      constructor() {
        super();
        window.addEventListener("position", this.send);
        queueMicrotask(() => this.send());
      }
      close() {
        window.removeEventListener("position", this.send);
      }
    }
    Object.defineProperty(window, "EventSource", { value: Stream });
  });
  await page.goto("/");
  await expect(page.locator(".vehicle")).toHaveCount(2);
});

test("cars keep moving through the last part of each observation interval", async ({
  page,
}) => {
  const samples = await page.evaluate(async () => {
    const car = document.querySelector('.vehicle[title="moving"] svg')!;
    const start = car.getBoundingClientRect().x;
    window.dispatchEvent(new CustomEvent("position", { detail: 0.01 }));
    const samples = [];
    const time = performance.now();
    while (performance.now() - time < 1250) {
      await new Promise(requestAnimationFrame);
      samples.push({
        ms: performance.now() - time,
        dx: car.getBoundingClientRect().x - start,
      });
    }
    return samples;
  });
  // 0.01 degrees at zoom 14 is 116.51 pixels.
  const distance = (0.01 * 256 * 2 ** 14) / 360;
  const end = samples.at(-1)!.dx;
  expect(end).toBeCloseTo(distance, 0);
  for (const portion of [0.25, 0.5, 0.85]) {
    const sample = samples.find((s) => s.ms >= portion * 1000)!;
    expect(Math.abs(sample.dx / distance - sample.ms / 1000)).toBeLessThan(
      0.08,
    );
  }
  console.log("observed frames", samples.length, "distance", end);
});

test("a location received during zoom follows the map before resuming", async ({
  page,
}) => {
  for (const [name, offset] of [
    ["Zoom in", 0.001],
    ["Zoom out", 0],
  ] as const) {
    const samples = await page.evaluate(
      async ({ name, offset }) => {
        const fixed = document.querySelector('.vehicle[title="fixed"] svg')!;
        const moving = document.querySelector('.vehicle[title="moving"] svg')!;
        const distance = () =>
          moving.getBoundingClientRect().x - fixed.getBoundingClientRect().x;
        const pane = document.querySelector(".leaflet-map-pane")!;
        const zooming = () => pane.classList.contains("leaflet-zoom-anim");
        const button = document.querySelector<HTMLButtonElement>(
          `button[aria-label="${name}"]`,
        )!;
        const start = distance();
        button.click();
        while (!zooming()) await new Promise(requestAnimationFrame);
        window.dispatchEvent(new CustomEvent("position", { detail: offset }));
        const during = [];
        while (zooming()) {
          during.push(distance());
          await new Promise(requestAnimationFrame);
        }
        const after = distance();
        await new Promise((resolve) => setTimeout(resolve, 1200));
        return { start, during, after, end: distance() };
      },
      { name, offset },
    );
    expect(samples.during.length).toBeGreaterThan(1);
    if (name === "Zoom in") {
      expect(Math.max(...samples.during.map(Math.abs))).toBeLessThan(1);
      expect(Math.abs(samples.after)).toBeLessThan(2);
      expect(samples.end).toBeCloseTo((0.001 * 256 * 2 ** 15) / 360, 0);
    } else {
      // Zooming out one level halves the separation, up to pixel rounding.
      expect(Math.abs(samples.after - samples.start / 2)).toBeLessThan(1.5);
      expect(Math.abs(samples.end)).toBeLessThan(1);
    }
    console.log(
      name,
      "initial, zoom end, settled",
      samples.start,
      samples.after,
      samples.end,
    );
  }
});

test("reduced motion applies the latest observation directly", async ({
  page,
}) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  const dx = await page.evaluate(async () => {
    const car = document.querySelector('.vehicle[title="moving"] svg')!;
    const start = car.getBoundingClientRect().x;
    window.dispatchEvent(new CustomEvent("position", { detail: 0.01 }));
    // Inspect the first visible movement, without waiting for interpolation.
    while (car.getBoundingClientRect().x === start)
      await new Promise(requestAnimationFrame);
    return car.getBoundingClientRect().x - start;
  });
  expect(dx).toBeCloseTo((0.01 * 256 * 2 ** 14) / 360, 0);
});
