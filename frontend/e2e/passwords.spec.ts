import { test, expect } from "@playwright/test";
import { startServer, type TestServer, openAdminPage } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18910 });
  for (const name of ["Alice", "Bob"]) {
    await server.adminFetch(`${server.adminApiBase}/participants`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name }),
    });
  }
});

test.afterAll(() => {
  server.cleanup();
});

test.describe.configure({ mode: "serial" });

test.describe("Passwords", () => {
  test("user sets a password and must use it to log in", async ({ page }) => {
    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Alice" }).click();
    await page.getByRole("button", { name: "Account" }).click();
    await page.getByLabel("New password").fill("secret123");
    await page.getByRole("button", { name: "Set password" }).click();
    await expect(page.getByText("Password set.")).toBeVisible();
    await page.getByRole("button", { name: "Logout" }).click();

    await page.getByRole("button", { name: "Alice" }).click();
    await page.getByLabel("Password").fill("wrongpass");
    await page.getByRole("button", { name: "Log in" }).click();
    await expect(page.getByText("Wrong password.")).toBeVisible();

    await page.getByLabel("Password").fill("secret123");
    await page.getByRole("button", { name: "Log in" }).click();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();
  });

  test("admin requires a password; user without one sets it at login", async ({
    page,
    browser,
  }) => {
    const adminPage = await openAdminPage(browser, server);
    await adminPage.getByLabel("Require a password for everyone").click();
    await expect(
      adminPage.getByLabel("Require a password for everyone"),
    ).toBeChecked();

    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Bob" }).click();
    await expect(page.getByText("this club requires a password")).toBeVisible();
    await page.getByLabel("New password").fill("bobsecret1");
    await page.getByRole("button", { name: "Log in" }).click();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();
  });

  test("admin clears a password", async ({ page, browser }) => {
    const adminPage = await openAdminPage(browser, server);
    await adminPage.getByLabel("Require a password for everyone").click();
    await expect(
      adminPage.getByLabel("Require a password for everyone"),
    ).not.toBeChecked();
    adminPage.on("dialog", (d) => d.accept());
    await adminPage
      .getByRole("button", { name: "Clear password of Alice" })
      .click();
    await expect(
      adminPage.getByRole("button", { name: "Clear password of Alice" }),
    ).not.toBeVisible();

    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Alice" }).click();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();
  });
});
