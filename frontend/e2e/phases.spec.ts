import { test, expect } from "@playwright/test";
import {
  startServer,
  type TestServer,
  openAdminPage,
  userFetch,
} from "./helpers";

let server: TestServer;
let hanaId: number;

test.beforeAll(async () => {
  server = await startServer({ port: 18950 });
  const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Hana" }),
  });
  hanaId = (await res.json()).id;
  await userFetch(server, hanaId, "/books", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title: "Dune", authors: "Frank Herbert" }),
  });
});

test.afterAll(() => {
  server.cleanup();
});

test("in the voting phase members vote but cannot nominate", async ({
  page,
  browser,
}) => {
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Hana" }).click();
  await expect(page.getByTestId("phase-banner")).toContainText(
    "Nominating phase.",
  );
  await expect(
    page.getByRole("heading", { name: "Your Nomination" }),
  ).toBeVisible();

  const adminPage = await openAdminPage(browser, server);
  await adminPage.getByRole("button", { name: "Voting" }).click();
  await expect(
    adminPage.getByRole("button", { name: "Voting" }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(adminPage.getByText("Nominations are frozen.")).toBeVisible();

  await page.reload();
  await expect(page.getByTestId("phase-banner")).toContainText("Voting phase.");
  await expect(
    page.getByRole("heading", { name: "Your Nomination" }),
  ).not.toBeVisible();
  await expect(page.getByRole("heading", { name: "Vote" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Save Votes" })).toBeVisible();
});
