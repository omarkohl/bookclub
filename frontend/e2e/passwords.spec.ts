import { test, expect } from "@playwright/test";
import { startServer, type TestServer } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18910 });
  for (const name of ["Alice", "Bob"]) {
    await fetch(`${server.adminApiBase}/participants`, {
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
  }) => {
    await page.goto(server.adminUrl);
    await page.getByLabel("Require a password for everyone").click();
    await expect(
      page.getByLabel("Require a password for everyone"),
    ).toBeChecked();

    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Bob" }).click();
    await expect(page.getByText("this club requires a password")).toBeVisible();
    await page.getByLabel("New password").fill("bobsecret1");
    await page.getByRole("button", { name: "Log in" }).click();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();
  });

  test("admin clears a password", async ({ page }) => {
    await page.goto(server.adminUrl);
    await page.getByLabel("Require a password for everyone").click();
    await expect(
      page.getByLabel("Require a password for everyone"),
    ).not.toBeChecked();
    page.on("dialog", (d) => d.accept());
    await page.getByRole("button", { name: "Clear password of Alice" }).click();
    await expect(
      page.getByRole("button", { name: "Clear password of Alice" }),
    ).not.toBeVisible();

    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Alice" }).click();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();
  });
});
