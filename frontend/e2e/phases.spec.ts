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

test("admin sets deadlines; members see them in club time", async ({
  page,
  browser,
}) => {
  const adminPage = await openAdminPage(browser, server);
  await adminPage.getByRole("button", { name: "Nominating" }).click();
  // The schedule form resets when the phase changes; wait for that first.
  await expect(
    adminPage.getByRole("button", { name: "Nominating" }),
  ).toHaveAttribute("aria-pressed", "true");
  await adminPage.getByLabel("Time zone").fill("Europe/Berlin");
  await adminPage.getByLabel("Nominating ends").fill("2099-01-10T18:00");
  await adminPage.getByLabel("Voting ends").fill("2099-01-17T18:00");
  await adminPage.getByRole("button", { name: "Save deadlines" }).click();
  await expect(adminPage.getByText("Deadlines saved.")).toBeVisible();

  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Hana" }).click();
  const banner = page.getByTestId("phase-banner");
  await expect(banner).toContainText(
    "Nominating ends 2099-01-10 18:00 (Europe/Berlin).",
  );
  await expect(banner).toContainText(
    "Voting ends 2099-01-17 18:00 (Europe/Berlin).",
  );
});

test("a deadline in the past is refused", async ({ browser }) => {
  const adminPage = await openAdminPage(browser, server);
  await adminPage.getByLabel("Nominating ends").fill("2001-01-01T00:00");
  await adminPage.getByRole("button", { name: "Save deadlines" }).click();
  await expect(
    adminPage.getByText("a deadline must be in the future"),
  ).toBeVisible();
});

test("deadline fields line up on phone and desktop", async ({ browser }) => {
  const adminPage = await openAdminPage(browser, server);
  for (const width of [390, 1024]) {
    await adminPage.setViewportSize({ width, height: 900 });
    const boxes = await Promise.all(
      ["Time zone", "Nominating ends", "Voting ends"].map(
        async (label) => (await adminPage.getByLabel(label).boundingBox())!,
      ),
    );
    for (const box of boxes) {
      expect(box.x).toBe(boxes[0].x);
      expect(box.width).toBe(boxes[0].width);
      expect(box.x + box.width).toBeLessThanOrEqual(width);
    }
  }
});
