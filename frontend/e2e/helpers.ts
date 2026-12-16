import { spawn, type ChildProcess } from "child_process";
import { mkdtempSync, rmSync } from "fs";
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
  process: ChildProcess;
  cleanup: () => void;
}

export async function startServer(
  opts: {
    clubSecret?: string;
    adminSecret?: string;
    port?: number;
  } = {},
): Promise<TestServer> {
  const clubSecret = opts.clubSecret ?? "testclub";
  const adminSecret = opts.adminSecret ?? "testadmin";
  const port = opts.port ?? 18081 + Math.floor(Math.random() * 1000);

  const tmpDir = mkdtempSync(join(tmpdir(), "bookclub-e2e-"));
  const dbPath = join(tmpDir, "test.db");

  const proc = spawn(join(PROJECT_ROOT, "bin/bookclub"), [], {
    env: {
      ...process.env,
      BOOKCLUB_PORT: String(port),
      BOOKCLUB_CLUB_SECRET: clubSecret,
      BOOKCLUB_ADMIN_SECRET: adminSecret,
      BOOKCLUB_DB_PATH: dbPath,
    },
    stdio: "pipe",
  });

  const url = `http://localhost:${port}`;

  // Wait for server to be ready
  await waitForServer(`${url}/api/${clubSecret}/health`, 5000);

  return {
    url,
    clubUrl: `${url}/${clubSecret}/`,
    adminUrl: `${url}/${clubSecret}/admin/${adminSecret}/`,
    apiBase: `${url}/api/${clubSecret}`,
    adminApiBase: `${url}/api/${clubSecret}/admin/${adminSecret}`,
    process: proc,
    cleanup: () => {
      proc.kill();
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
