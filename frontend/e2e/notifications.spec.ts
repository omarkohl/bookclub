import { test, expect } from "@playwright/test";
import { startServer, type TestServer, userFetch } from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18960, smtp: true });
});

test.afterAll(() => {
  server.cleanup();
});

test("member chooses which reminder emails to get", async ({ page }) => {
  const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: "Ines" }),
  });
  const { id } = await res.json();

  await userFetch(server, id, "/password", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ new_password: "inessecret" }),
  });
  await server.adminFetch(`${server.adminApiBase}/participants/${id}/email`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email: "ines@example.com", skip_confirmation: true }),
  });
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Ines" }).click();
  await page.getByLabel("Password").fill("inessecret");
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await page.getByRole("button", { name: "Account" }).click();

  const started = page.getByLabel("Voting starts");
  const reminder = page.getByLabel(
    "Reminder 24 hours before nominations close, if you have not nominated",
  );
  await expect(started).toBeChecked();
  await expect(reminder).not.toBeChecked();

  await started.click();
  await expect(started).not.toBeChecked();
  await page.reload();
  await page.getByRole("button", { name: "Account" }).click();
  await expect(page.getByLabel("Voting starts")).not.toBeChecked();
});

test("an invalid unsubscribe link shows an error", async ({ page }) => {
  await page.goto(`${server.clubUrl}unsubscribe/1.revealed.00`);
  await expect(page.getByText("this link is not valid")).toBeVisible();
});
