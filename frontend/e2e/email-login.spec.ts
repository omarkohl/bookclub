import { test, expect } from "@playwright/test";
import {
  startServer,
  type TestServer,
  openAdminPage,
  waitForMail,
} from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18940, smtp: true });
});

test.afterAll(() => {
  server.cleanup();
});

/** Creates a participant; with an address, the admin sets it without confirmation. */
async function addParticipant(name: string, email?: string): Promise<number> {
  const res = await server.adminFetch(`${server.adminApiBase}/participants`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name }),
  });
  const { id } = await res.json();
  if (email) {
    await server.adminFetch(`${server.adminApiBase}/participants/${id}/email`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, skip_confirmation: true }),
    });
  }
  return id;
}

function link(text: string, kind: string): string {
  const m = text.match(new RegExp(`http://\\S+/${kind}/[0-9a-f]{64}`));
  if (!m) throw new Error(`no ${kind} link in: ${text}`);
  return m[0];
}

test("user adds an email address and confirms it", async ({ page }) => {
  await addParticipant("Carla");
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Carla" }).click();
  await page.getByRole("button", { name: "Account" }).click();
  await page.getByLabel("Email address").fill("carla@example.com");
  await page.getByRole("button", { name: "Add email" }).click();
  await expect(
    page.getByText("We sent a link to carla@example.com"),
  ).toBeVisible();

  const mail = await waitForMail(server, "carla@example.com");
  await page.goto(link(mail.text, "confirm-email"));
  await expect(
    page.getByText("Your email address carla@example.com is confirmed."),
  ).toBeVisible();

  // From now on Carla logs in by email only.
  await page.getByRole("link", { name: "Go to the club page" }).click();
  await page.getByRole("button", { name: "Logout" }).click();
  await page.getByRole("button", { name: "Carla" }).click();
  await expect(
    page.getByRole("button", { name: "Email me a link" }),
  ).toBeVisible();
});

test("a member with a password needs it to change the address", async ({
  page,
}) => {
  await addParticipant("Hana");
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Hana" }).click();
  await page.getByRole("button", { name: "Account" }).click();
  await page.getByLabel("New password").fill("hanasecret");
  await page.getByRole("button", { name: "Set password" }).click();
  await expect(page.getByText("Password set.")).toBeVisible();

  const current = page.getByLabel("Current password for the email change");
  const add = page.getByRole("button", { name: "Add email" });
  await page.getByLabel("Email address").fill("hana@example.com");
  await expect(add).toBeDisabled();
  await current.fill("wrongpass");
  await add.click();
  await expect(page.getByText("Current password is wrong.")).toBeVisible();
  await current.fill("hanasecret");
  await add.click();
  await expect(
    page.getByText("We sent a link to hana@example.com"),
  ).toBeVisible();
});

test("magic link opened in the same browser logs it in", async ({ page }) => {
  await addParticipant("Dora", "dora@example.com");
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Dora" }).click();
  await page.getByRole("button", { name: "Email me a link" }).click();
  await expect(page.getByText("Check your email.")).toBeVisible();

  const mail = await waitForMail(server, "dora@example.com");
  const tab = await page.context().newPage();
  await tab.goto(link(mail.text, "login"));
  await expect(tab.getByRole("button", { name: "Logout" })).toBeVisible();
  // The waiting tab notices the login too.
  await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();
});

test("magic link opened on another device shows a code for the first browser", async ({
  browser,
}) => {
  await addParticipant("Emil", "emil@example.com");
  const a = await (await browser.newContext()).newPage();
  const b = await (await browser.newContext()).newPage();

  await a.goto(server.clubUrl);
  await a.getByRole("button", { name: "Emil" }).click();
  await a.getByRole("button", { name: "Email me a link" }).click();
  const mail = await waitForMail(server, "emil@example.com");

  await b.goto(link(mail.text, "login"));
  const code = await b.getByLabel("Login code").textContent();
  expect(code).toMatch(/^\d{6}$/);
  await expect(b.getByText("This device stays logged out.")).toBeVisible();

  await a.getByLabel("Code").fill(code!);
  await a.getByRole("button", { name: "Log in with code" }).click();
  await expect(a.getByRole("button", { name: "Logout" })).toBeVisible();

  await b.goto(server.clubUrl);
  await expect(b.getByText("Who are you?")).toBeVisible();
});

test("the other device can log in instead", async ({ browser }) => {
  await addParticipant("Finn", "finn@example.com");
  const a = await (await browser.newContext()).newPage();
  const b = await (await browser.newContext()).newPage();

  await a.goto(server.clubUrl);
  await a.getByRole("button", { name: "Finn" }).click();
  await a.getByRole("button", { name: "Email me a link" }).click();
  const mail = await waitForMail(server, "finn@example.com");

  await b.goto(link(mail.text, "login"));
  await b
    .getByRole("button", { name: "Log in on this device instead" })
    .click();
  await expect(b.getByRole("button", { name: "Logout" })).toBeVisible();
});

test("an invalid link shows an error", async ({ page }) => {
  await page.goto(`${server.clubUrl}login/${"0".repeat(64)}`);
  await expect(page.getByText("this link is not valid")).toBeVisible();
});

test("an address that an admin sets needs confirmation", async ({
  browser,
  page,
}) => {
  await addParticipant("Gina");
  const adminPage = await openAdminPage(browser, server);
  await adminPage.getByRole("button", { name: "Set email of Gina" }).click();
  await adminPage.getByLabel("Email address of Gina").fill("gina@example.com");
  await expect(adminPage.getByLabel("Send a confirmation link")).toBeChecked();
  await adminPage.getByRole("button", { name: "Send link" }).click();
  const gina = adminPage
    .getByRole("listitem")
    .filter({ hasText: "gina@example.com" });
  await expect(gina.getByText("not confirmed yet")).toBeVisible();

  const mail = await waitForMail(server, "gina@example.com");
  await page.goto(link(mail.text, "confirm-email"));
  await expect(
    page.getByText("Your email address gina@example.com is confirmed."),
  ).toBeVisible();

  await adminPage.reload();
  await expect(gina).toBeVisible();
  await expect(gina.getByText("not confirmed yet")).toBeHidden();
});

test("an admin can skip the confirmation; only admins see the address", async ({
  browser,
  page,
}) => {
  await addParticipant("Jana");
  const adminPage = await openAdminPage(browser, server);
  await adminPage.getByRole("button", { name: "Set email of Jana" }).click();
  await adminPage.getByLabel("Email address of Jana").fill("jana@example.com");
  await adminPage.getByLabel("Send a confirmation link").uncheck();
  await adminPage.getByRole("button", { name: "Save", exact: true }).click();
  const jana = adminPage
    .getByRole("listitem")
    .filter({ hasText: "jana@example.com" });
  await expect(jana).toBeVisible();
  await expect(jana.getByText("not confirmed yet")).toBeHidden();
  expect(server.mails.some((m) => m.to.includes("jana@example.com"))).toBe(
    false,
  );

  const res = await fetch(`${server.apiBase}/participants`);
  expect(await res.text()).not.toContain("jana@example.com");

  await page.goto(server.clubUrl);
  await page.getByRole("button", { name: "Jana" }).click();
  await expect(
    page.getByRole("button", { name: "Email me a link" }),
  ).toBeVisible();

  // Remove it again.
  adminPage.once("dialog", (d) => d.accept());
  await adminPage.getByRole("button", { name: "Set email of Jana" }).click();
  await adminPage.getByRole("button", { name: "Remove email" }).click();
  await expect(adminPage.getByText("jana@example.com")).toBeHidden();
});
