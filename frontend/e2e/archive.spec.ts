import { test, expect, type Page } from "@playwright/test";
import {
  startServer,
  type TestServer,
  openAdminPage,
  userFetch,
} from "./helpers";

let server: TestServer;
let aliceId: number;

test.beforeAll(async () => {
  server = await startServer({ port: 19300 });
  for (const name of ["Alice", "Bob"]) {
    const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name }),
    });
    if (name === "Alice") aliceId = (await res.json()).id;
  }
  const book = await userFetch(server, aliceId, "/books", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title: "Dune", authors: "Frank Herbert" }),
  });
  await userFetch(server, aliceId, "/votes", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      votes: [{ book_id: (await book.json()).id, credits: 49 }],
    }),
  });
});

test.afterAll(() => {
  server.cleanup();
});

async function logIn(page: Page, name: string) {
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name }).click();
}

const readSection = (page: Page) =>
  page.locator("section").filter({
    has: page.getByRole("heading", { name: "Read Books" }),
  });

test("descriptions are Markdown without raw HTML or images", async ({
  page,
}) => {
  await userFetch(server, aliceId, "/backlog", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      title: "Emma",
      authors: "Jane Austen",
      description:
        "*Witty*\n\n<b>raw</b> ![cover](https://example.com/c.png) [bad](javascript:alert(1))",
    }),
  });
  await logIn(page, "Alice");
  const item = page.getByTestId("backlog-item").filter({ hasText: "Emma" });
  await expect(item.locator("em")).toHaveText("Witty");
  await expect(item.getByText("<b>raw</b>")).toBeVisible();
  await expect(item.locator("img")).toHaveCount(0);
  await expect(item.locator('a[href^="javascript:"]')).toHaveCount(0);
});

test.describe.serial("Archive of read books", () => {
  test("admin archives a book", async ({ browser }) => {
    const admin = await openAdminPage(browser, server);
    admin.on("dialog", (dialog) => dialog.accept());
    await admin.getByRole("button", { name: "Archive Dune" }).click();
    await expect(readSection(admin).getByText("Dune")).toBeVisible();
    await expect(
      admin.getByRole("button", { name: "Archive Dune" }),
    ).toHaveCount(0);
  });

  test("member gets a reminder and rates the book", async ({ page }) => {
    await logIn(page, "Alice");
    const reminder = page.getByTestId("rating-reminder");
    await expect(reminder).toContainText("Dune");
    await reminder.getByRole("button", { name: "Rate Dune" }).click();

    const section = readSection(page);
    await section.getByRole("radio", { name: "9 stars" }).check();
    await section.getByLabel("Review (optional)").fill("**Very** sandy.");
    await section.getByRole("button", { name: "Save" }).click();

    await expect(section.getByText("Your rating: 9/10")).toBeVisible();
    await expect(section.getByText("Very sandy.")).toBeVisible();
    await expect(section.locator("strong")).toHaveText("Very");
    await expect(reminder).toHaveCount(0);
  });

  test("others are visible only after rating", async ({ page }) => {
    await logIn(page, "Bob");
    const section = readSection(page);
    await section.getByText("Vote history: score 7.00").click();
    await expect(section.getByText("49 credits")).toBeVisible();
    await expect(
      section.getByText("Rate this book to see what others think."),
    ).toBeVisible();
    await expect(section.getByText("Very sandy.")).toHaveCount(0);

    await section.getByRole("button", { name: "Rate Dune" }).click();
    await section.getByRole("radio", { name: "4 stars" }).check();
    await section.getByRole("button", { name: "Save" }).click();

    await expect(section.getByText("Alice: 9/10")).toBeVisible();
    await expect(section.getByText("Very sandy.")).toBeVisible();
  });

  test("deleting a review needs a clear confirmation", async ({ page }) => {
    await logIn(page, "Alice");
    const section = readSection(page);
    const messages: string[] = [];
    page.on("dialog", (dialog) => {
      messages.push(dialog.message());
      void dialog.dismiss();
    });

    await section
      .getByRole("button", { name: "Delete your rating of Dune" })
      .click();
    await expect(section.getByText("Very sandy.")).toBeVisible();
    expect(messages[0]).toContain("your review");

    // Saving an empty review deletes it too.
    await section
      .getByRole("button", { name: "Edit your rating of Dune" })
      .click();
    await section.getByLabel("Review (optional)").fill("");
    await section.getByRole("button", { name: "Save" }).click();
    await expect.poll(() => messages[1]).toContain("Delete your review");
    await section.getByRole("button", { name: "Cancel" }).click();
    await expect(section.getByText("Very sandy.")).toBeVisible();

    page.removeAllListeners("dialog");
    page.on("dialog", (dialog) => dialog.accept());
    await section
      .getByRole("button", { name: "Delete your rating of Dune" })
      .click();
    await expect(
      section.getByText("Rate this book to see what others think."),
    ).toBeVisible();
  });
});

test("a new round offers to archive the winner", async ({ browser }) => {
  const json = { "Content-Type": "application/json" };
  const res = await userFetch(server, aliceId, "/books", {
    method: "POST",
    headers: json,
    body: JSON.stringify({ title: "Winner", authors: "Someone" }),
  });
  await userFetch(server, aliceId, "/votes", {
    method: "POST",
    headers: json,
    body: JSON.stringify({
      votes: [{ book_id: (await res.json()).id, credits: 9 }],
    }),
  });
  await server.adminFetch(`${server.adminApiBase}/phase`, {
    method: "PUT",
    headers: json,
    body: JSON.stringify({ phase: "revealed" }),
  });

  const admin = await openAdminPage(browser, server);
  let message = "";
  admin.on("dialog", (dialog) => {
    message = dialog.message();
    void dialog.accept();
  });
  await admin.getByRole("button", { name: "Nominating" }).click();

  await expect(readSection(admin).getByText("Winner")).toBeVisible();
  expect(message).toContain("Winner");
});
