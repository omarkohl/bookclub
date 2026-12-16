import { test, expect } from "@playwright/test";
import { startServer, type TestServer } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18990 });
});

test.afterAll(() => {
  server.cleanup();
});

test("the page has an icon and a link preview", async ({ page, request }) => {
  await page.goto(server.clubUrl);
  await expect(page).toHaveTitle("Book Club");
  const meta = (property: string) =>
    page.locator(`meta[property="${property}"]`).getAttribute("content");
  expect(await meta("og:title")).toBe("Book Club");
  expect(await meta("og:description")).toContain("quadratic voting");
  // Link previews need an absolute image URL.
  const image = await meta("og:image");
  expect(image).toBe(`${server.clubUrl}og-image.png`);
  const res = await request.get(image!);
  expect(res.ok()).toBe(true);
  expect(res.headers()["content-type"]).toBe("image/png");
});

test("icons load on deep links too", async ({ page, request }) => {
  await page.goto(`${server.clubUrl}login/sometoken`);
  for (const rel of ["icon", "apple-touch-icon", "manifest"]) {
    const href = await page
      .locator(`link[rel="${rel}"]`)
      .evaluate((el: HTMLLinkElement) => el.href);
    const res = await request.get(href);
    expect(res.ok(), `${rel} at ${href}`).toBe(true);
    expect(res.headers()["content-type"]).not.toContain("text/html");
  }
});
