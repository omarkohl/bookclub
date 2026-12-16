import { test, expect } from "@playwright/test";
import {
  startServer,
  type TestServer,
  openAdminPage,
  waitForMail,
} from "./helpers";

let server: TestServer;

test.beforeAll(async () => {
  server = await startServer({ port: 18930, smtp: true });
});

test.afterAll(() => {
  server.cleanup();
});

test("admin sends a test email", async ({ browser }) => {
  const adminPage = await openAdminPage(browser, server);
  await adminPage.getByLabel("Test email address").fill("olga@example.com");
  await adminPage.getByRole("button", { name: "Send test email" }).click();
  await expect(adminPage.getByText("Test email sent.")).toBeVisible();

  const mail = await waitForMail(server, "olga@example.com");
  expect(mail.subject).toContain("test email");
  expect(mail.text).toContain("Email sending works.");
});

test("email section explains how to turn email on", async ({ browser }) => {
  const plain = await startServer({ port: 18931 });
  try {
    const adminPage = await openAdminPage(browser, plain);
    await expect(adminPage.getByText("Email is off.")).toBeVisible();
  } finally {
    plain.cleanup();
  }
});
