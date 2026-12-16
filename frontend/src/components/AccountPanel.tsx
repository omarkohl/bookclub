import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "../api";
import type { Participant } from "../types";
import { NotificationSettings } from "./NotificationSettings";
import { Help } from "./Help";
import { HELP } from "../help";

const inputClass =
  "w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2";
const buttonClass =
  "rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50";

async function errorText(res: Response, fallback: string): Promise<string> {
  const body = await res.json().catch(() => ({}));
  switch (body.error) {
    case "invalid_password":
      return "Current password is wrong.";
    case "locked_out":
      return "Too many wrong attempts. Wait one minute.";
    default:
      return body.error || fallback;
  }
}

/** Account settings: password and email address. */
export function AccountPanel({
  apiBase,
  me,
  emailEnabled,
}: {
  apiBase: string;
  me: Participant;
  emailEnabled: boolean;
}) {
  const queryClient = useQueryClient();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const done = (msg: string) => {
    setCurrent("");
    setNext("");
    setError("");
    setMessage(msg);
    queryClient.invalidateQueries({ queryKey: ["me"] });
    queryClient.invalidateQueries({ queryKey: ["participants"] });
  };

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setMessage("");
    const res = await apiFetch(`${apiBase}/password`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ current_password: current, new_password: next }),
    });
    setBusy(false);
    if (!res.ok) {
      setError(await errorText(res, "Failed to save password"));
      return;
    }
    done(
      me.has_password
        ? "Password changed. Your other devices are logged out."
        : "Password set.",
    );
  };

  const remove = async () => {
    setBusy(true);
    setMessage("");
    const res = await apiFetch(`${apiBase}/password`, {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ current_password: current }),
    });
    setBusy(false);
    if (!res.ok) {
      setError(await errorText(res, "Failed to remove password"));
      return;
    }
    done("Password removed.");
  };

  return (
    <section className="mt-4 rounded-lg border border-stone-200 bg-white p-4">
      <h2 className="font-semibold">
        Account <Help {...HELP.login} />
      </h2>
      <p className="mt-1 text-sm text-stone-500">
        {me.has_password
          ? "Your account has a password."
          : "Set a password so that nobody else can log in as you."}
      </p>
      <form onSubmit={save} className="mt-3 space-y-2">
        {me.has_password && (
          <input
            type="password"
            autoComplete="current-password"
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
            placeholder="Current password"
            aria-label="Current password"
            className={inputClass}
          />
        )}
        <input
          type="password"
          autoComplete="new-password"
          minLength={8}
          value={next}
          onChange={(e) => setNext(e.target.value)}
          placeholder="New password (at least 8 characters)"
          aria-label="New password"
          className={inputClass}
        />
        <div className="flex gap-2">
          <button
            type="submit"
            disabled={busy || next.length < 8}
            className={buttonClass}
          >
            {me.has_password ? "Change password" : "Set password"}
          </button>
          {me.has_password && (
            <button
              type="button"
              onClick={remove}
              disabled={busy || !current}
              className="rounded-lg px-4 py-2 text-sm font-medium text-red-600 transition-colors hover:bg-red-50 disabled:opacity-50"
            >
              Remove password
            </button>
          )}
        </div>
      </form>
      {error && (
        <p role="alert" className="mt-2 text-sm text-red-600">
          {error}
        </p>
      )}
      {message && (
        <p role="status" className="mt-2 text-sm text-green-700">
          {message}
        </p>
      )}
      {(emailEnabled || me.email) && (
        <EmailSection apiBase={apiBase} me={me} emailEnabled={emailEnabled} />
      )}
    </section>
  );
}

/** Set, change or remove your email address. A new address needs confirmation. */
function EmailSection({
  apiBase,
  me,
  emailEnabled,
}: {
  apiBase: string;
  me: Participant;
  emailEnabled: boolean;
}) {
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setMessage("");
    setError("");
    const res = await apiFetch(`${apiBase}/email`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email }),
    });
    setBusy(false);
    if (!res.ok) {
      setError(await errorText(res, "Failed to save email address"));
      return;
    }
    setMessage(
      `We sent a link to ${email.trim()}. Open it to confirm the address.`,
    );
    setEmail("");
  };

  const remove = async () => {
    setBusy(true);
    setMessage("");
    setError("");
    const res = await apiFetch(`${apiBase}/email`, { method: "DELETE" });
    setBusy(false);
    if (!res.ok) {
      setError(await errorText(res, "Failed to remove email address"));
      return;
    }
    setMessage("Email address removed.");
    queryClient.invalidateQueries({ queryKey: ["me"] });
  };

  return (
    <div className="mt-6 border-t border-stone-200 pt-4">
      <h3 className="text-sm font-semibold">Email</h3>
      <p className="mt-1 text-sm text-stone-500">
        {me.email
          ? `Your address: ${me.email}. You log in with a link sent to it${me.has_password ? " or with your password" : ""}.`
          : "Add an address to log in with a link sent by email. Only you and the admins can see it."}
      </p>
      {emailEnabled && (
        <form onSubmit={save} className="mt-3 space-y-2">
          <input
            type="email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="name@example.com"
            aria-label="Email address"
            className={inputClass}
          />
          <div className="flex gap-2">
            <button
              type="submit"
              disabled={busy || !email.trim()}
              className={buttonClass}
            >
              {me.email ? "Change email" : "Add email"}
            </button>
            {me.email && (
              <button
                type="button"
                onClick={remove}
                disabled={busy}
                className="rounded-lg px-4 py-2 text-sm font-medium text-red-600 transition-colors hover:bg-red-50 disabled:opacity-50"
              >
                Remove email
              </button>
            )}
          </div>
        </form>
      )}
      {error && (
        <p role="alert" className="mt-2 text-sm text-red-600">
          {error}
        </p>
      )}
      {message && (
        <p role="status" className="mt-2 text-sm text-green-700">
          {message}
        </p>
      )}
      {emailEnabled && me.email && <NotificationSettings apiBase={apiBase} />}
    </div>
  );
}
