import { test, expect } from "@playwright/test";
import { startServer, type TestServer, userFetch } from "./helpers";

let server: TestServer;
let kimId: number;

test.beforeAll(async () => {
  server = await startServer({ port: 19000 });
  const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Kim" }),
  });
  kimId = (await res.json()).id;
});

test.afterAll(() => {
  server.cleanup();
});

test.describe("German browser", () => {
  test.use({ locale: "de-DE" });

  test("shows German by default", async ({ page }) => {
    await page.goto(server.clubUrl);
    await expect(
      page.getByRole("heading", { name: "Wer bist du?" }),
    ).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "de");
  });
});

test("the switcher changes the language, keeps it and tells the server", async ({
  page,
}) => {
  await page.goto(server.clubUrl);
  await expect(
    page.getByRole("heading", { name: "Who are you?" }),
  ).toBeVisible();
  await page.getByRole("combobox", { name: "Language" }).selectOption("de");
  await expect(
    page.getByRole("heading", { name: "Wer bist du?" }),
  ).toBeVisible();

  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Wer bist du?" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Kim" }).click();
  await expect(
    page.getByRole("heading", { name: "Deine Nominierung" }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { name: "Backlog" })).toBeVisible();
  await expect
    .poll(async () => {
      const res = await userFetch(server, kimId, "/me");
      return (await res.json()).language;
    })
    .toBe("de");
});
