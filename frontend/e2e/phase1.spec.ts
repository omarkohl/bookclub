import { test, expect } from "@playwright/test";
import { startServer, type TestServer, openAdminPage } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server.cleanup();
});

test.describe("Phase 1: Participants & Identity Selection", () => {
  test("admin adds and removes participants", async ({ browser }) => {
    const adminPage = await openAdminPage(browser, server);

    // Should see admin adminPage
    await expect(
      adminPage.getByRole("heading", { name: "Book Club Admin" }),
    ).toBeVisible();
    // Only the admin exists so far
    const items = adminPage
      .locator("section")
      .filter({
        has: adminPage.getByRole("heading", { name: "Participants" }),
      })
      .getByRole("listitem");
    await expect(items).toHaveCount(1);

    // Add Alice
    await adminPage.getByLabel("Participant name").fill("Alice");
    await adminPage.getByRole("button", { name: "Add", exact: true }).click();
    await expect(adminPage.getByText("Alice")).toBeVisible();

    // Add Bob
    await adminPage.getByLabel("Participant name").fill("Bob");
    await adminPage.getByRole("button", { name: "Add", exact: true }).click();
    await expect(adminPage.getByText("Bob")).toBeVisible();

    // Admin, Alice, Bob
    await expect(items).toHaveCount(3);

    // Delete Alice
    await adminPage.getByRole("button", { name: "Delete Alice" }).click();
    await expect(items).toHaveCount(2);
    await expect(adminPage.getByText("Alice")).not.toBeVisible();
    await expect(adminPage.getByText("Bob")).toBeVisible();
  });

  test("admin cannot add duplicate participant", async ({ browser }) => {
    const adminPage = await openAdminPage(browser, server);

    // Bob already exists from previous test — add Charlie, then duplicate
    await adminPage.getByLabel("Participant name").fill("Charlie");
    await adminPage.getByRole("button", { name: "Add", exact: true }).click();
    await expect(adminPage.getByText("Charlie")).toBeVisible();

    await adminPage.getByLabel("Participant name").fill("Charlie");
    await adminPage.getByRole("button", { name: "Add", exact: true }).click();
    await expect(
      adminPage.getByText("participant already exists"),
    ).toBeVisible();
  });

  test("user picks their name from participant list", async ({ page }) => {
    await page.goto(server.clubUrl);

    // Should see participant picker
    await expect(
      page.getByRole("heading", { name: "Who are you?" }),
    ).toBeVisible();

    // Pick Bob
    await page.getByRole("button", { name: "Bob" }).click();
    await expect(page.getByText("Bob")).toBeVisible();
    await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();

    // Refresh — should persist selection
    await page.reload();
    await expect(page.getByText("Bob")).toBeVisible();

    // Logout user
    await page.getByRole("button", { name: "Logout" }).click();
    await expect(
      page.getByRole("heading", { name: "Who are you?" }),
    ).toBeVisible();
  });
});
