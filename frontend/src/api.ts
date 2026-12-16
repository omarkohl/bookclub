export type View = "user" | "admin" | "setup";

/**
 * Parse the URL path: /{club}/, /{club}/admin/ or /{club}/setup/{token}.
 */
export function getPathSegments(): {
  clubSecret: string;
  view: View;
  setupToken: string | null;
} {
  const parts = window.location.pathname.split("/").filter(Boolean);
  const clubSecret = parts[0] || "";
  if (parts[1] === "admin") {
    return { clubSecret, view: "admin", setupToken: null };
  }
  if (parts[1] === "setup" && parts[2]) {
    return { clubSecret, view: "setup", setupToken: parts[2] };
  }
  return { clubSecret, view: "user", setupToken: null };
}

/**
 * User API base: /api/{club_secret}
 */
export function getApiBase(): string {
  if (import.meta.env.VITE_API_BASE) {
    return import.meta.env.VITE_API_BASE;
  }
  const { clubSecret } = getPathSegments();
  return `/api/${clubSecret}`;
}

/**
 * Admin API base: /api/{club_secret}/admin
 */
export function getAdminApiBase(): string {
  if (import.meta.env.VITE_ADMIN_API_BASE) {
    return import.meta.env.VITE_ADMIN_API_BASE;
  }
  const { clubSecret } = getPathSegments();
  return `/api/${clubSecret}/admin`;
}

/** Event sent when the server says the session is missing or expired. */
export const UNAUTHORIZED_EVENT = "bookclub:unauthorized";

/**
 * fetch for endpoints that need a session. On 401 it tells the app to show
 * the login screen again.
 */
export async function apiFetch(
  input: string,
  init?: RequestInit,
): Promise<Response> {
  const res = await fetch(input, init);
  if (res.status === 401) {
    window.dispatchEvent(new Event(UNAUTHORIZED_EVENT));
  }
  return res;
}
