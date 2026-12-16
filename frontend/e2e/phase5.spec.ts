import { test, expect } from "@playwright/test";
import {
  startServer,
  type TestServer,
  userFetch,
  openAdminPage,
} from "./helpers";

let server: TestServer;
let aliceId: number;
let bobId: number;

test.beforeAll(async () => {
  server = await startServer({ port: 18400 });

  const adminApi = server.adminApiBase;
  await server.adminFetch(`${adminApi}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Alice" }),
  });
  await server.adminFetch(`${adminApi}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Bob" }),
  });

  const res = await fetch(`${server.apiBase}/participants`);
  const participants = await res.json();
  aliceId = participants.find((p: { name: string }) => p.name === "Alice").id;
  bobId = participants.find((p: { name: string }) => p.name === "Bob").id;

  // Both nominate
  await userFetch(server, aliceId, "/books", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      title: "Dune",
      authors: "Frank Herbert",
    }),
  });
  await userFetch(server, bobId, "/books", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      title: "Neuromancer",
      authors: "William Gibson",
    }),
  });

  const booksRes = await userFetch(server, aliceId, "/books");
  const books = await booksRes.json();
  const dune = books.find((b: { title: string }) => b.title === "Dune");
  const neuro = books.find((b: { title: string }) => b.title === "Neuromancer");

  // Alice votes 80 credits
  await userFetch(server, aliceId, "/votes", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      votes: [
        { book_id: dune.id, credits: 50 },
        { book_id: neuro.id, credits: 30 },
      ],
    }),
  });

  // Bob votes 40 credits
  await userFetch(server, bobId, "/votes", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      votes: [{ book_id: dune.id, credits: 40 }],
    }),
  });
});

test.afterAll(() => {
  server.cleanup();
});

test.describe("Phase 5: Credit Budget Management", () => {
  test("admin changes budget, over-budget user's votes are cleared", async ({
    browser,
  }) => {
    // Admin navigates to admin page
    const adminPage = await openAdminPage(browser, server);

    // Verify current budget is shown
    await expect(adminPage.getByText("Credit Budget:")).toBeVisible();
    await expect(adminPage.getByText("100", { exact: true })).toBeVisible();

    // Enter new budget that's lower (50)
    await adminPage.getByLabel("New credit budget").fill("50");
    await adminPage.getByRole("button", { name: "Update" }).click();

    // Should see confirmation warning about affected users
    await expect(adminPage.getByText("1 user")).toBeVisible();
    await expect(adminPage.getByText("clear votes")).toBeVisible();

    // Confirm the change
    await adminPage.getByRole("button", { name: "Confirm" }).click();

    // Wait for confirmation dialog to disappear — means PUT completed and votes were cleared
    await expect(
      adminPage.getByRole("button", { name: "Confirm" }),
    ).not.toBeVisible();

    // Verify Alice's votes were cleared via API
    const aliceVotes = await userFetch(server, aliceId, "/votes");
    const aliceData = await aliceVotes.json();
    expect(aliceData).toHaveLength(0);

    // Verify Bob's votes are still there
    const bobVotes = await userFetch(server, bobId, "/votes");
    const bobData = await bobVotes.json();
    expect(bobData).toHaveLength(1);
  });

  test("no confirmation when no users affected", async ({ browser }) => {
    // Budget is currently 50, raise to 200 (no one affected)
    const adminPage = await openAdminPage(browser, server);
    await adminPage.getByLabel("New credit budget").fill("200");
    await adminPage.getByRole("button", { name: "Update" }).click();

    // Should not see confirmation, budget updates directly
    await expect(
      adminPage.getByRole("button", { name: "Confirm" }),
    ).not.toBeVisible();
    await adminPage.waitForFunction(() =>
      document.body.textContent?.includes("200"),
    );
  });
});
