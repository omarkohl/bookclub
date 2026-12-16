import { spawn, type ChildProcess } from "child_process";
import type { Browser, Page } from "@playwright/test";
import { mkdtempSync, rmSync } from "fs";
import { createServer, type AddressInfo, type Server } from "net";
import { tmpdir } from "os";
import { join, dirname } from "path";
import { fileURLToPath } from "url";

const __dirname = dirname(fileURLToPath(import.meta.url));
const PROJECT_ROOT = join(__dirname, "../..");

export interface TestServer {
  url: string;
  clubUrl: string;
  adminUrl: string;
  apiBase: string;
  adminApiBase: string;
  /** One-time link to create the first admin (used up unless bootstrap: false). */
  setupUrl: string;
  /** Session cookie ("name=value") of the bootstrap admin. */
  adminCookie: string;
  /** fetch with the admin's session cookie. */
  adminFetch: (url: string, init?: RequestInit) => Promise<Response>;
  /** Emails received by the fake SMTP server (only with smtp: true). */
  mails: ReceivedMail[];
  process: ChildProcess;
  cleanup: () => void;
}

export interface ReceivedMail {
  to: string;
  subject: string;
  /** Decoded text/plain part. */
  text: string;
  raw: string;
}

export const ADMIN_NAME = "Admin";
export const ADMIN_PASSWORD = "adminpass1";

export async function startServer(
  opts: {
    clubSecret?: string;
    port?: number;
    /** Create the admin "Admin" through the setup link (default true). */
    bootstrap?: boolean;
    /** Start a fake SMTP server and turn email on. */
    smtp?: boolean;
    /** Name of the bootstrap admin (default ADMIN_NAME). */
    adminName?: string;
  } = {},
): Promise<TestServer> {
  const clubSecret = opts.clubSecret ?? "testclub";
  const port = opts.port ?? 18081 + Math.floor(Math.random() * 1000);

  const tmpDir = mkdtempSync(join(tmpdir(), "bookclub-e2e-"));
  const dbPath = join(tmpDir, "test.db");

  const mails: ReceivedMail[] = [];
  let smtpServer: Server | null = null;
  const smtpEnv: Record<string, string> = {};
  if (opts.smtp) {
    smtpServer = await startFakeSMTP(mails);
    Object.assign(smtpEnv, {
      BOOKCLUB_SMTP_HOST: "127.0.0.1",
      BOOKCLUB_SMTP_PORT: String((smtpServer.address() as AddressInfo).port),
      BOOKCLUB_SMTP_TLS: "none",
      BOOKCLUB_SMTP_FROM: "Book Club <club@example.com>",
      BOOKCLUB_BASE_URL: `http://localhost:${port}`,
    });
  }

  const proc = spawn(join(PROJECT_ROOT, "bin/bookclub"), [], {
    env: {
      ...process.env,
      ...smtpEnv,
      BOOKCLUB_PORT: String(port),
      BOOKCLUB_CLUB_SECRET: clubSecret,
      BOOKCLUB_DB_PATH: dbPath,
    },
    stdio: "pipe",
  });

  // The server logs a one-time link to create the first admin.
  let log = "";
  const setupToken = new Promise<string>((resolve) => {
    proc.stderr?.on("data", (chunk: Buffer) => {
      log += chunk.toString();
      const m = log.match(/\/setup\/([0-9a-f]{64})/);
      if (m) resolve(m[1]);
    });
  });

  const url = `http://localhost:${port}`;
  const apiBase = `${url}/api/${clubSecret}`;

  // Wait for server to be ready
  await waitForServer(`${apiBase}/health`, 5000);

  const token = await setupToken;
  let adminCookie = "";
  if (opts.bootstrap ?? true) {
    const res = await fetch(`${apiBase}/setup/${token}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        name: opts.adminName ?? ADMIN_NAME,
        password: ADMIN_PASSWORD,
      }),
    });
    if (!res.ok) throw new Error(`bootstrap admin: ${res.status}`);
    adminCookie = (res.headers.get("set-cookie") ?? "").split(";")[0];
  }

  return {
    url,
    clubUrl: `${url}/${clubSecret}/`,
    adminUrl: `${url}/${clubSecret}/admin/`,
    apiBase,
    adminApiBase: `${apiBase}/admin`,
    setupUrl: `${url}/${clubSecret}/setup/${token}`,
    adminCookie,
    adminFetch: (u, init = {}) => {
      const headers = new Headers(init.headers);
      headers.set("Cookie", adminCookie);
      return fetch(u, { ...init, headers });
    },
    mails,
    process: proc,
    cleanup: () => {
      proc.kill();
      smtpServer?.close();
      rmSync(tmpDir, { recursive: true, force: true });
    },
  };
}

async function waitForServer(url: string, timeoutMs: number): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await fetch(url);
      if (res.ok) return;
    } catch {
      // Server not ready yet
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`Server at ${url} did not start within ${timeoutMs}ms`);
}

const sessionCookies = new Map<string, string>();

/**
 * fetch against the user API as a given participant. Logs in once per
 * (server, participant) and sends the session cookie.
 */
export async function userFetch(
  server: TestServer,
  participantId: number,
  path: string,
  init: RequestInit = {},
): Promise<Response> {
  const key = `${server.url}#${participantId}`;
  let cookie = sessionCookies.get(key);
  if (!cookie) {
    const res = await fetch(`${server.apiBase}/login`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ participant_id: participantId }),
    });
    if (!res.ok) throw new Error(`login as ${participantId}: ${res.status}`);
    cookie = (res.headers.get("set-cookie") ?? "").split(";")[0];
    sessionCookies.set(key, cookie);
  }
  const headers = new Headers(init.headers);
  headers.set("Cookie", cookie);
  return fetch(`${server.apiBase}${path}`, { ...init, headers });
}

/** Opens the admin page in a new browser context logged in as the admin. */
export async function openAdminPage(
  browser: Browser,
  server: TestServer,
): Promise<Page> {
  const context = await browser.newContext();
  const [name, value] = server.adminCookie.split("=");
  await context.addCookies([{ name, value, url: server.url }]);
  const page = await context.newPage();
  await page.goto(server.adminUrl);
  return page;
}

function decodeQuotedPrintable(s: string): string {
  const bytes = s
    .replace(/=\r?\n/g, "")
    .replace(/=([0-9A-F]{2})/g, (_, h) => String.fromCharCode(parseInt(h, 16)));
  return Buffer.from(bytes, "latin1").toString("utf8");
}

function parseMail(raw: string): ReceivedMail {
  const header = (name: string) =>
    raw.match(new RegExp(`^${name}: (.*)$`, "mi"))?.[1]?.trim() ?? "";
  const textPart =
    raw.match(
      /Content-Type: text\/plain[^\r\n]*\r?\n[^\r\n]*\r?\n\r?\n([\s\S]*?)\r?\n--/,
    )?.[1] ?? "";
  return {
    to: header("To"),
    subject: header("Subject"),
    text: decodeQuotedPrintable(textPart),
    raw,
  };
}

/** A minimal SMTP server (no TLS, no auth) that records messages. */
function startFakeSMTP(mails: ReceivedMail[]): Promise<Server> {
  const server = createServer((sock) => {
    let buf = "";
    let inData = false;
    let data = "";
    const reply = (s: string) => sock.write(s + "\r\n");
    reply("220 fake");
    sock.on("data", (chunk) => {
      buf += chunk.toString("latin1");
      let i: number;
      while ((i = buf.indexOf("\r\n")) >= 0) {
        const line = buf.slice(0, i);
        buf = buf.slice(i + 2);
        if (inData) {
          if (line === ".") {
            inData = false;
            mails.push(parseMail(data));
            data = "";
            reply("250 ok");
          } else {
            data += (line.startsWith("..") ? line.slice(1) : line) + "\r\n";
          }
          continue;
        }
        const cmd = line.toUpperCase();
        if (cmd.startsWith("EHLO") || cmd.startsWith("HELO")) reply("250 fake");
        else if (cmd.startsWith("DATA")) {
          inData = true;
          reply("354 go");
        } else if (cmd.startsWith("QUIT")) {
          reply("221 bye");
          sock.end();
        } else reply("250 ok");
      }
    });
  });
  return new Promise((resolve) =>
    server.listen(0, "127.0.0.1", () => resolve(server)),
  );
}

/** Waits until a mail to `to` arrives and returns the newest one. */
export async function waitForMail(
  server: TestServer,
  to: string,
  count = 1,
  timeoutMs = 5000,
): Promise<ReceivedMail> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const forTo = server.mails.filter((m) => m.to.includes(to));
    if (forTo.length >= count) return forTo[forTo.length - 1];
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error(`no mail to ${to} within ${timeoutMs}ms`);
}
