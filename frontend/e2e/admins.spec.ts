import { test, expect } from "@playwright/test";
import {
  startServer,
  type TestServer,
  openAdminPage,
  userFetch,
} from "./helpers";

test.describe("Admins", () => {
  test("setup link creates the first admin once", async ({ page }) => {
    const fresh = await startServer({ port: 18920, bootstrap: false });
    try {
      await page.goto(fresh.setupUrl);
      await expect(page.getByText("Create the first admin")).toBeVisible();
      await page.getByLabel("Your name").fill("Olga");
      await page.getByLabel("Password").fill("olgapass1");
      await page.getByRole("button", { name: "Continue" }).click();
      await expect(
        page.getByRole("heading", { name: "Book Club Admin" }),
      ).toBeVisible();

      await page.goto(fresh.setupUrl);
      await expect(page.getByText("This link is not valid")).toBeVisible();
    } finally {
      fresh.cleanup();
    }
  });

  test.describe("with an admin", () => {
    let server: TestServer;
    let bobId: number;

    test.beforeAll(async () => {
      server = await startServer({ port: 18921 });
      const res = await server.adminFetch(
        `${server.adminApiBase}/participants`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name: "Bob" }),
        },
      );
      bobId = (await res.json()).id;
    });

    test.afterAll(() => {
      server.cleanup();
    });

    test("non-admin cannot use the admin page", async ({ page }) => {
      await page.goto(server.clubUrl);
      await page.getByRole("button", { name: "Bob" }).click();
      await expect(page.getByRole("button", { name: "Logout" })).toBeVisible();
      await expect(page.getByRole("link", { name: "Admin" })).not.toBeVisible();

      await page.goto(server.adminUrl);
      await expect(page.getByText("Bob is not an admin.")).toBeVisible();
    });

    test("admin promotes a participant with a password", async ({
      page,
      browser,
    }) => {
      await userFetch(server, bobId, "/password", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ new_password: "bobsecret1" }),
      });

      const adminPage = await openAdminPage(browser, server);
      await adminPage.getByRole("button", { name: "Make admin Bob" }).click();
      await expect(
        adminPage.getByRole("button", { name: "Remove admin rights of Bob" }),
      ).toBeVisible();

      await page.goto(server.clubUrl);
      await page.getByRole("button", { name: "Bob" }).click();
      await page.getByLabel("Password").fill("bobsecret1");
      await page.getByRole("button", { name: "Log in" }).click();
      await page.getByRole("link", { name: "Admin" }).click();
      await expect(
        page.getByRole("heading", { name: "Book Club Admin" }),
      ).toBeVisible();
    });
  });
});
