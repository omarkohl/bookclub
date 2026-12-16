import { test, expect } from "@playwright/test";
import { startServer, type TestServer, userFetch } from "./helpers";

let server: TestServer;
let idaId: number;

test.beforeAll(async () => {
  server = await startServer({ port: 18970 });
  const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Ida" }),
  });
  idaId = (await res.json()).id;
  for (let i = 1; i <= 45; i++) {
    await userFetch(server, idaId, "/backlog", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        title: `Backlog Book ${i}`,
        authors: i === 7 ? "Zora Writer" : "Some Author",
        description: i === 9 ? "Mentions Zora inside" : "",
      }),
    });
  }
});

test.afterAll(() => {
  server.cleanup();
});

test("backlog shows pages of 20; search shows all matches, title first", async ({
  page,
}) => {
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Ida" }).click();
  const items = page.getByTestId("backlog-item");
  await expect(items).toHaveCount(20);

  const more = page.getByRole("button", { name: "Show more" });
  await more.click();
  await expect(items).toHaveCount(40);
  await more.click();
  await expect(items).toHaveCount(45);
  await expect(more).not.toBeVisible();

  await page.getByLabel("Search backlog").fill("Book 1");
  // Book 1 and Book 10–19.
  await expect(items).toHaveCount(11);
  await expect(more).not.toBeVisible();

  await userFetch(server, idaId, "/backlog", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title: "Zora's Journey", authors: "Anon" }),
  });
  await page.reload();
  await page.getByLabel("Search backlog").fill("zora");
  await expect(items).toHaveCount(3);
  await expect(items.nth(0)).toContainText("Zora's Journey");
  await expect(items.nth(1)).toContainText("Backlog Book 7");
  await expect(items.nth(2)).toContainText("Backlog Book 9");
});

test("a book added in the UI shows at the top of the backlog", async ({
  page,
}) => {
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Ida" }).click();
  await page.getByRole("button", { name: "Add Book" }).click();
  await page.getByLabel("Backlog book title").fill("Fresh Arrival");
  await page.getByLabel("Backlog author(s)").fill("New Author");
  await page.getByRole("button", { name: "Add to Backlog" }).click();
  await expect(page.getByTestId("backlog-item").first()).toContainText(
    "Fresh Arrival",
  );
});
