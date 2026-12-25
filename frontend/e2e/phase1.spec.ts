import { test, expect } from "@playwright/test";
import { startServer, type TestServer } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer();
});

test.afterAll(() => {
  server.cleanup();
});

test.describe("Phase 1: Participants & Identity Selection", () => {
  test("admin adds and removes participants", async ({ page }) => {
    // Load the empty status first, so that only a refresh can fill it
    const statusLoaded = page.waitForResponse("**/participant-stats");
    await page.goto(server.adminUrl);
    await statusLoaded;
    const participants = page.locator("section").filter({
      has: page.getByRole("heading", { name: "Participants" }),
    });
    const status = page.locator("section").filter({
      has: page.getByRole("heading", { name: "Status" }),
    });

    // Should see admin page
    await expect(
      page.getByRole("heading", { name: "Book Club Admin" }),
    ).toBeVisible();
    await expect(page.getByText("No participants yet")).toBeVisible();

    // Add Alice
    await page.getByLabel("Participant name").fill("Alice");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect(participants.getByText("Alice")).toBeVisible();

    // Add Bob
    await page.getByLabel("Participant name").fill("Bob");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect(participants.getByText("Bob")).toBeVisible();
    await expect(status.getByText("Alice")).toBeVisible();
    await expect(status.getByText("Bob")).toBeVisible();

    // Should show both participants
    const items = participants.getByRole("listitem");
    await expect(items).toHaveCount(2);

    // Delete Alice
    await page.getByRole("button", { name: "Delete Alice" }).click();
    await expect(items).toHaveCount(1);
    await expect(participants.getByText("Alice")).not.toBeVisible();
    await expect(status.getByText("Alice")).not.toBeVisible();
    await expect(participants.getByText("Bob")).toBeVisible();
  });

  test("admin cannot add duplicate participant", async ({ page }) => {
    await page.goto(server.adminUrl);
    const participants = page.locator("section").filter({
      has: page.getByRole("heading", { name: "Participants" }),
    });

    // Bob already exists from previous test — add Charlie, then duplicate
    await page.getByLabel("Participant name").fill("Charlie");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect(participants.getByText("Charlie")).toBeVisible();

    await page.getByLabel("Participant name").fill("Charlie");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect(page.getByText("participant already exists")).toBeVisible();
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

  test("user sees empty state when no participants exist", async ({ page }) => {
    // Start a fresh server with no participants
    const fresh = await startServer({ port: 18090 });
    try {
      await page.goto(fresh.clubUrl);
      await expect(
        page.getByText("No participants have been added yet"),
      ).toBeVisible();
    } finally {
      fresh.cleanup();
    }
  });
});
