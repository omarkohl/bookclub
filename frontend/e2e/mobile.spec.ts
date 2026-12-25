import { test, expect, type Page } from "@playwright/test";
import {
  startServer,
  type TestServer,
  openAdminPage,
  userFetch,
} from "./helpers";

let server: TestServer;

// The narrowest common phone.
const PHONE = { width: 360, height: 740 };

test.beforeAll(async () => {
  server = await startServer({ port: 18965, smtp: true });
  const { id } = await (await server.adminFetch(`${server.apiBase}/me`)).json();
  // An admin with a password and an address has the most buttons.
  await server.adminFetch(`${server.adminApiBase}/participants/${id}/email`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      email: "a.rather.long.address@mail.example.com",
      skip_confirmation: true,
    }),
  });
});

test.afterAll(() => {
  server.cleanup();
});

async function expectNoSidewaysScroll(page: Page) {
  const { content, screen } = await page.evaluate(() => ({
    content: document.documentElement.scrollWidth,
    screen: document.documentElement.clientWidth,
  }));
  expect(content).toBeLessThanOrEqual(screen);
}

for (const [code, account] of [
  ["en", "Account"],
  ["de", "Konto"],
]) {
  test(`all pages fit on a phone (${code})`, async ({ browser }) => {
    const page = await openAdminPage(browser, server);
    await page.setViewportSize(PHONE);
    await page.getByRole("combobox").first().selectOption(code);
    await expect(
      page.getByText("a.rather.long.address@mail.example.com"),
    ).toBeVisible();
    await expectNoSidewaysScroll(page);

    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: account }).click();
    await expectNoSidewaysScroll(page);
  });
}

test("the app name and the language are on one line", async ({ page }) => {
  await page.setViewportSize(PHONE);
  await page.goto(server.clubUrl);
  const name = page.getByRole("heading", { name: "Book Club" });
  await expect(name).toHaveCount(1);
  const a = (await name.boundingBox())!;
  const b = (await page.getByLabel("Language").boundingBox())!;
  expect(b.y).toBeLessThan(a.y + a.height);
  expect(a.y).toBeLessThan(b.y + b.height);
});

test("the remaining credits stay visible while voting", async ({ browser }) => {
  for (const title of ["One", "Two"]) {
    const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: `Reader ${title}` }),
    });
    const { id } = await res.json();
    await userFetch(server, id, "/books", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        title,
        authors: "A",
        description: "x ".repeat(90),
      }),
    });
  }
  const page = await openAdminPage(browser, server);
  await page.setViewportSize({ width: 360, height: 300 });
  await page.goto(server.clubUrl);
  const last = page.getByRole("spinbutton").last();
  await last.evaluate((el) => el.scrollIntoView({ block: "end" }));
  await expect(last).toBeInViewport();
  await expect(page.getByTestId("remaining-credits")).toBeInViewport();
});
