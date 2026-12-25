import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { apiFetch } from "../api";
import type { Participant } from "../types";
import { NotificationSettings } from "./NotificationSettings";
import { Help } from "./Help";

const inputClass =
  "w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2";
const buttonClass =
  "rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50";

async function errorText(res: Response, t: TFunction): Promise<string> {
  const body = await res.json().catch(() => ({}));
  switch (body.error) {
    case "invalid_password":
      return t("account.wrongCurrent");
    case "locked_out":
      return t("login.lockedOut");
    default:
      return body.error || t("account.saveFailed");
  }
}

/** Account settings: password and email address. */
export function AccountPanel({
  apiBase,
  me,
  emailEnabled,
  onLogoutEverywhere,
}: {
  apiBase: string;
  me: Participant;
  emailEnabled: boolean;
  onLogoutEverywhere: () => void;
}) {
  const { t } = useTranslation();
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
      setError(await errorText(res, t));
      return;
    }
    done(
      me.has_password ? t("account.passwordChanged") : t("account.passwordSet"),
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
      setError(await errorText(res, t));
      return;
    }
    done(t("account.passwordRemoved"));
  };

  return (
    <section className="mt-4 rounded-lg border border-stone-200 bg-white p-4">
      <h2 className="font-semibold">
        {t("account.heading")} <Help topic="login" />
      </h2>
      <p className="mt-1 text-sm text-stone-500">
        {me.has_password
          ? t("account.hasPassword")
          : t("account.setPasswordHint")}
      </p>
      <form onSubmit={save} className="mt-3 space-y-2">
        {me.has_password && (
          <input
            type="password"
            autoComplete="current-password"
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
            placeholder={t("account.currentPassword")}
            aria-label={t("account.currentPassword")}
            className={inputClass}
          />
        )}
        <input
          type="password"
          autoComplete="new-password"
          minLength={8}
          value={next}
          onChange={(e) => setNext(e.target.value)}
          placeholder={t("account.newPasswordHint")}
          aria-label={t("account.newPassword")}
          className={inputClass}
        />
        <div className="flex flex-wrap gap-2">
          <button
            type="submit"
            disabled={busy || next.length < 8}
            className={buttonClass}
          >
            {me.has_password
              ? t("account.changePassword")
              : t("account.setPassword")}
          </button>
          {me.has_password && (
            <button
              type="button"
              onClick={remove}
              disabled={busy || !current}
              className="rounded-lg px-4 py-2 text-sm font-medium text-red-600 transition-colors hover:bg-red-50 disabled:opacity-50"
            >
              {t("account.removePassword")}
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
      <div className="mt-6 border-t border-stone-200 pt-4">
        <h3 className="text-sm font-semibold">{t("account.devices")}</h3>
        <p className="mt-1 text-sm text-stone-500">
          {t("account.devicesHint")}
        </p>
        <button
          type="button"
          onClick={onLogoutEverywhere}
          className="mt-3 rounded-lg border border-stone-300 px-4 py-2 text-sm font-medium text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
        >
          {t("account.logoutEverywhere")}
        </button>
      </div>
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
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [current, setCurrent] = useState("");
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
      body: JSON.stringify({ email, current_password: current }),
    });
    setBusy(false);
    if (!res.ok) {
      setError(await errorText(res, t));
      return;
    }
    setMessage(t("account.linkSent", { email: email.trim() }));
    setEmail("");
    setCurrent("");
  };

  const remove = async () => {
    setBusy(true);
    setMessage("");
    setError("");
    const res = await apiFetch(`${apiBase}/email`, {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ current_password: current }),
    });
    setBusy(false);
    if (!res.ok) {
      setError(await errorText(res, t));
      return;
    }
    setCurrent("");
    setMessage(t("account.emailRemoved"));
    queryClient.invalidateQueries({ queryKey: ["me"] });
  };

  // The server asks for the password: an address is a login method.
  const needsPassword = me.has_password && !current;

  return (
    <div className="mt-6 border-t border-stone-200 pt-4">
      <h3 className="text-sm font-semibold">{t("account.email")}</h3>
      <p className="mt-1 text-sm text-stone-500">
        {me.email
          ? t(
              me.has_password
                ? "account.yourAddressAndPassword"
                : "account.yourAddress",
              { email: me.email },
            )
          : t("account.addAddressHint")}
      </p>
      {emailEnabled && (
        <form onSubmit={save} className="mt-3 space-y-2">
          <input
            type="email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="name@example.com"
            aria-label={t("account.emailAddress")}
            className={inputClass}
          />
          {me.has_password && (
            <input
              type="password"
              autoComplete="current-password"
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
              placeholder={t("account.currentPassword")}
              aria-label={t("account.currentPasswordForEmail")}
              className={inputClass}
            />
          )}
          <div className="flex flex-wrap gap-2">
            <button
              type="submit"
              disabled={busy || !email.trim() || needsPassword}
              className={buttonClass}
            >
              {me.email ? t("account.changeEmail") : t("account.addEmail")}
            </button>
            {me.email && (
              <button
                type="button"
                onClick={remove}
                disabled={busy || needsPassword}
                className="rounded-lg px-4 py-2 text-sm font-medium text-red-600 transition-colors hover:bg-red-50 disabled:opacity-50"
              >
                {t("account.removeEmail")}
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
