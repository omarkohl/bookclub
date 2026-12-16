import { test, expect } from "@playwright/test";
import { startServer, type TestServer, userFetch } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18980 });
  const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Jo" }),
  });
  const joId = (await res.json()).id;
  await userFetch(server, joId, "/books", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title: "Dune", authors: "Frank Herbert" }),
  });
});

test.afterAll(() => {
  server.cleanup();
});

test("help buttons explain the main concepts", async ({ page }) => {
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Jo" }).click();

  const topics: [string, string][] = [
    ["Help: Phases", "A round has three phases."],
    ["Help: Nominations", "Each member nominates one book"],
    ["Help: Quadratic voting", "4 credits give 2 votes"],
    ["Help: Backlog", "shared list of books for later rounds"],
  ];
  for (const [name, text] of topics) {
    const button = page.getByRole("button", { name });
    await expect(page.getByText(text)).not.toBeVisible();
    await button.click();
    await expect(button).toHaveAttribute("aria-expanded", "true");
    await expect(page.getByText(text)).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByText(text)).not.toBeVisible();
  }

  await page.getByRole("button", { name: "Account" }).click();
  await page.getByRole("button", { name: "Help: Login" }).click();
  await expect(page.getByText("log in with a password")).toBeVisible();
});

test("help buttons are centered on the text next to them", async ({ page }) => {
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Jo" }).click();
  await page.getByRole("button", { name: "Help: Backlog" }).waitFor();

  // Distance from the button center to the center of the capital letters
  // of the text just before it.
  const offsets = await page.evaluate(() =>
    [...document.querySelectorAll("button[aria-label^='Help:']")].map((b) => {
      const text =
        b.parentElement!.previousSibling ??
        b.parentElement!.parentElement!.lastChild;
      const range = document.createRange();
      range.selectNodeContents(text!);
      const rects = range.getClientRects();
      const line = rects[rects.length - 1];
      const style = getComputedStyle(b.parentElement!.parentElement!);
      const ctx = document.createElement("canvas").getContext("2d")!;
      ctx.font = `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
      const m = ctx.measureText("H");
      const capMid =
        line.top + m.fontBoundingBoxAscent - m.actualBoundingBoxAscent / 2;
      const box = b.getBoundingClientRect();
      return Math.abs((box.top + box.bottom) / 2 - capMid);
    }),
  );
  expect(offsets).toHaveLength(4);
  for (const offset of offsets) expect(offset).toBeLessThan(1);
});

test("help texts stay on the screen on a phone", async ({ page }) => {
  const width = 390;
  await page.setViewportSize({ width, height: 844 });
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Jo" }).click();
  const buttons = page.getByRole("button", { name: "Help:" });
  await expect(buttons).toHaveCount(4);
  for (const button of await buttons.all()) {
    await button.click();
    const box = (await page.getByRole("note").boundingBox())!;
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(width);
    await page.keyboard.press("Escape");
  }
});
