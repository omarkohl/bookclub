import { test, type Browser, type Locator, type Page } from "@playwright/test";
import { join } from "path";
import { startServer, type TestServer, userFetch } from "../e2e/helpers";

const OUT = join(import.meta.dirname, "../../docs/screenshots");

// The bootstrap admin is also a normal member.
const ADMIN = "Alice";
const MEMBERS = ["Bob", "Carol", "Dan", "Eve", "Frank"];
// Nominated by, in order: Alice, Bob, Carol, Dan.
const BOOKS = [
  {
    title: "Middlemarch",
    authors: "George Eliot",
    description: "Hopes and compromises in a provincial English town.",
  },
  {
    title: "Frankenstein",
    authors: "Mary Shelley",
    description: "A scientist creates life and then abandons it.",
  },
  {
    title: "The Brothers Karamazov",
    authors: "Fyodor Dostoevsky",
    description: "Three brothers, a murdered father, faith and doubt.",
  },
  {
    title: "Moby-Dick",
    authors: "Herman Melville",
    description: "Captain Ahab hunts the white whale that took his leg.",
  },
];
const BACKLOG = [
  ["Pride and Prejudice", "Jane Austen"],
  ["War and Peace", "Leo Tolstoy"],
  ["The Odyssey", "Homer"],
];
// Credits per member for each book, in BOOKS order. Eve is shown voting;
// Frank has not voted yet.
const VOTES: Record<string, number[]> = {
  Alice: [36, 25, 16, 0],
  Bob: [49, 0, 25, 9],
  Carol: [16, 64, 0, 4],
  Dan: [25, 25, 25, 25],
};
const EVE_VOTES = { Frankenstein: 49, Middlemarch: 25, "Moby-Dick": 16 };

const PHONE = { width: 390, height: 844 };

let server: TestServer;
const ids: Record<string, number> = {};

const json = (body: unknown, method = "POST"): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

/** fetch against the user API as a member; Alice uses the admin session. */
function as(name: string, path: string, init: RequestInit) {
  return name === ADMIN
    ? server.adminFetch(`${server.apiBase}${path}`, init)
    : userFetch(server, ids[name], path, init);
}

/** Wall time in the club zone, `days` from now at 20:00. */
function inDays(days: number): string {
  const d = new Date(Date.now() + days * 86_400_000);
  return `${d.toISOString().slice(0, 10)}T20:00`;
}

test.beforeAll(async () => {
  server = await startServer({ port: 19100, smtp: true, adminName: ADMIN });
  for (const name of MEMBERS) {
    const res = await server.adminFetch(
      `${server.adminApiBase}/participants`,
      json({ name }),
    );
    ids[name] = (await res.json()).id;
  }
  const me = await server.adminFetch(`${server.apiBase}/me`);
  ids[ADMIN] = (await me.json()).id;

  // Bob logs in with a password or an email link.
  await as("Bob", "/password", json({ new_password: "bobsecret" }, "PUT"));

  const bookIds: number[] = [];
  const nominators = [ADMIN, "Bob", "Carol", "Dan"];
  for (const [i, book] of BOOKS.entries()) {
    const res = await as(nominators[i], "/books", json(book));
    bookIds.push((await res.json()).id);
  }
  for (const [title, authors] of BACKLOG) {
    await as("Eve", "/backlog", json({ title, authors }));
  }
  for (const [name, credits] of Object.entries(VOTES)) {
    const votes = credits
      .map((c, j) => ({ book_id: bookIds[j], credits: c }))
      .filter((v) => v.credits > 0);
    await as(name, "/votes", json({ votes }));
  }
  // This ends the session that as("Bob") uses, so it comes after his votes.
  await server.adminFetch(
    `${server.adminApiBase}/participants/${ids.Bob}/email`,
    json({ email: "bob@example.com", skip_confirmation: true }, "PUT"),
  );

  await server.adminFetch(
    `${server.adminApiBase}/schedule`,
    json(
      {
        timezone: "Europe/Berlin",
        nominating_deadline: inDays(3),
        voting_deadline: inDays(10),
      },
      "PUT",
    ),
  );
});

test.afterAll(() => server.cleanup());

/** A phone-sized page, logged in with `cookie` if given. */
async function phone(browser: Browser, locale = "en-US", cookie?: string) {
  const context = await browser.newContext({
    viewport: PHONE,
    deviceScaleFactor: 2,
    locale,
    // The CSP blocks the style that addStyleTag adds.
    bypassCSP: true,
  });
  if (cookie) {
    const [name, value] = cookie.split("=");
    await context.addCookies([{ name, value, url: server.url }]);
  }
  return context.newPage();
}

/**
 * Saves a screenshot: the viewport, or from the top of `from` to the bottom
 * of `to` (one phone screen high if `to` is not given).
 */
async function shoot(page: Page, name: string, from?: Locator, to?: Locator) {
  // The footer shows the build version, which changes with every build.
  await page.addStyleTag({ content: "footer { visibility: hidden; }" });
  await page.evaluate(() => (document.activeElement as HTMLElement)?.blur());
  const path = join(OUT, `${name}.png`);
  if (!from) {
    await page.screenshot({ path });
    return;
  }
  // boundingBox is relative to the viewport, the clip to the page.
  const scrollY = await page.evaluate(() => window.scrollY);
  const pad = 16;
  const top = (await from.boundingBox())!.y + scrollY - pad;
  const end = to && (await to.boundingBox())!;
  const height = end ? end.y + scrollY + end.height + pad - top : PHONE.height;
  await page.screenshot({
    path,
    fullPage: true,
    clip: { x: 0, y: top, width: PHONE.width, height },
  });
}

async function loginByName(page: Page, name: string) {
  await page.goto(server.clubUrl);
  await page.getByRole("button", { name }).click();
}

test("README screenshots", async ({ browser }) => {
  // 1. Login in German: Bob can use a password or an email link.
  const login = await phone(browser, "de-DE");
  await loginByName(login, "Bob");
  await login.getByLabel("Passwort").waitFor();
  await shoot(login, "login");

  // 2. Eve spreads her credits over the nominated books.
  const eve = await phone(browser);
  await loginByName(eve, "Eve");
  await eve.getByRole("heading", { name: "Vote" }).waitFor();
  for (const [title, credits] of Object.entries(EVE_VOTES)) {
    await eve.getByLabel(`Credits for ${title}`).fill(String(credits));
  }
  await eve.getByText("Saved").waitFor();
  await shoot(eve, "voting", eve.getByRole("heading", { name: "Vote" }));

  // 3. The admin sees phase, deadlines and who has not voted yet.
  const admin = await phone(browser, "en-US", server.adminCookie);
  await admin.goto(server.adminUrl);
  const status = admin.getByRole("heading", { name: "Status" });
  await status.waitFor();
  await shoot(
    admin,
    "admin",
    admin.getByRole("heading", { name: "Phase" }),
    status.locator("xpath=.."),
  );

  // 4. After the reveal: scores, with the breakdown of the winner.
  await admin.getByRole("button", { name: "Revealed" }).click();
  await admin
    .getByRole("button", { name: "Revealed" })
    .and(admin.locator("[aria-pressed=true]"))
    .waitFor();
  await eve.reload();
  await eve.getByRole("heading", { name: "Results" }).waitFor();
  await eve.getByRole("button", { name: "breakdown" }).first().click();
  await shoot(eve, "results", eve.getByRole("heading", { name: "Results" }));
});
