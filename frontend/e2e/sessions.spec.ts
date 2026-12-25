import { test, expect } from "@playwright/test";
import { startServer, type TestServer } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18900 });
  await server.adminFetch(`${server.adminApiBase}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Alice" }),
  });
});

test.afterAll(() => {
  server.cleanup();
});

test.describe("Sessions", () => {
  test("login survives reload; logout returns to picker", async ({ page }) => {
    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Alice" }).click();
    await expect(page.getByText("Alice")).toBeVisible();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();

    await page.reload();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();

    await page.getByRole("button", { name: "Logout" }).click();
    await expect(page.getByText("Who are you?")).toBeVisible();
  });

  test("log out everywhere ends sessions on other devices", async ({
    browser,
  }) => {
    const a = await (await browser.newContext()).newPage();
    const b = await (await browser.newContext()).newPage();
    for (const p of [a, b]) {
      await p.goto(server.clubUrl);
      await p.getByRole("button", { name: "Alice" }).click();
      await expect(p.getByRole("button", { name: "Logout" })).toBeVisible();
    }

    const everywhere = a.getByRole("button", { name: "Log out everywhere" });
    await expect(everywhere).toBeHidden();
    await a.getByRole("button", { name: "Account" }).click();
    await everywhere.click();
    await expect(a.getByText("Who are you?")).toBeVisible();

    await b.reload();
    await expect(b.getByText("Who are you?")).toBeVisible();
  });
});
