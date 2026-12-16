import { test, expect } from "@playwright/test";
import {
  startServer,
  type TestServer,
  userFetch,
  openAdminPage,
} from "./helpers";

let server: TestServer;
let aliceId: number;

test.beforeAll(async () => {
  server = await startServer({ port: 18300 });

  // Setup: create participants and nominations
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
  const alice = participants.find((p: { name: string }) => p.name === "Alice");
  const bob = participants.find((p: { name: string }) => p.name === "Bob");
  aliceId = alice.id;

  // Both nominate books
  await userFetch(server, alice.id, "/books", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      title: "Dune",
      authors: "Frank Herbert",
    }),
  });
  await userFetch(server, bob.id, "/books", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      title: "Neuromancer",
      authors: "William Gibson",
    }),
  });

  // Alice votes
  const booksRes = await userFetch(server, alice.id, "/books");
  const books = await booksRes.json();
  const dune = books.find((b: { title: string }) => b.title === "Dune");
  const neuro = books.find((b: { title: string }) => b.title === "Neuromancer");

  await userFetch(server, alice.id, "/votes", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      votes: [
        { book_id: dune.id, credits: 25 },
        { book_id: neuro.id, credits: 9 },
      ],
    }),
  });

  // Bob votes
  await userFetch(server, bob.id, "/votes", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      votes: [
        { book_id: dune.id, credits: 4 },
        { book_id: neuro.id, credits: 36 },
      ],
    }),
  });
});

test.afterAll(() => {
  server.cleanup();
});

test.describe("Phase 4: Voting State & Results", () => {
  test("admin reveals results and user sees them", async ({
    page,
    browser,
  }) => {
    // Admin reveals results
    const adminPage = await openAdminPage(browser, server);
    await expect(
      adminPage.getByRole("button", { name: "Nominating" }),
    ).toHaveAttribute("aria-pressed", "true");
    await adminPage.getByRole("button", { name: "Revealed" }).click();
    await expect(
      adminPage.getByRole("button", { name: "Revealed" }),
    ).toHaveAttribute("aria-pressed", "true");

    // User sees scores (not vote inputs)
    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Alice" }).click();

    // Should see "Results" heading, not "Vote"
    await expect(page.getByRole("heading", { name: "Results" })).toBeVisible();

    // Should see scores (one per book)
    await expect(page.getByText("score").first()).toBeVisible();

    // Should NOT see remaining credits or Save Votes button
    await expect(page.getByTestId("remaining-credits")).not.toBeVisible();
    await expect(
      page.getByRole("button", { name: "Save Votes" }),
    ).not.toBeVisible();

    // Nomination section should be hidden
    await expect(
      page.getByRole("heading", { name: "Your Nomination" }),
    ).not.toBeVisible();
  });

  test("nominations are frozen when results revealed", async () => {
    // Try to nominate via API — should be rejected
    const res = await userFetch(server, aliceId, "/books", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        title: "Forbidden Book",
        authors: "Nobody",
      }),
    });
    expect(res.status).toBe(409);
  });

  test("voting is locked when results revealed", async () => {
    // Try to vote via API — should be rejected
    const res = await userFetch(server, aliceId, "/votes", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        votes: [{ book_id: 1, credits: 10 }],
      }),
    });
    expect(res.status).toBe(409);
  });

  test("admin starts a new round and user can vote again", async ({
    page,
    browser,
  }) => {
    // Admin reopens
    const adminPage = await openAdminPage(browser, server);
    await adminPage.getByRole("button", { name: "Nominating" }).click();
    await expect(
      adminPage.getByRole("button", { name: "Nominating" }),
    ).toHaveAttribute("aria-pressed", "true");

    // User can now see vote inputs
    await page.goto(server.clubUrl);
    await page.getByRole("button", { name: "Alice" }).click();

    await expect(page.getByRole("heading", { name: "Vote" })).toBeVisible();
    await expect(page.getByTestId("remaining-credits")).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Save Votes" }),
    ).toBeVisible();

    // Nomination section should be visible again
    await expect(
      page.getByRole("heading", { name: "Your Nomination" }),
    ).toBeVisible();
  });
});
