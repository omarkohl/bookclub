import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Participant } from "../types";

const POLL_MS = 3000;
// A link is valid for 15 minutes; stop polling after that.
const POLL_FOR_MS = 15 * 60 * 1000;

const inputClass =
  "w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2";
const buttonClass =
  "w-full rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50";

/**
 * Magic link login. After "Email me a link" this browser waits: it is
 * logged in when the link is opened in this browser (seen by polling /me),
 * or when the code shown on another device is entered here.
 */
export function EmailLogin({
  apiBase,
  participant,
  onLoggedIn,
}: {
  apiBase: string;
  participant: Participant;
  onLoggedIn: (p: Participant) => void;
}) {
  const { t } = useTranslation();
  const [sent, setSent] = useState(false);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!sent) return;
    const started = Date.now();
    const timer = setInterval(async () => {
      if (Date.now() - started > POLL_FOR_MS) {
        clearInterval(timer);
        return;
      }
      const res = await fetch(`${apiBase}/me`);
      if (res.ok) {
        clearInterval(timer);
        onLoggedIn(await res.json());
      }
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [sent, apiBase, onLoggedIn]);

  const request = async () => {
    setBusy(true);
    setError("");
    const res = await fetch(`${apiBase}/login/email`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ participant_id: participant.id }),
    });
    setBusy(false);
    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      setError(body.error || t("login.sendFailed"));
      return;
    }
    setSent(true);
  };

  const submitCode = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    const res = await fetch(`${apiBase}/login/email/code`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ code: code.trim() }),
    });
    setBusy(false);
    if (!res.ok) {
      setError(t("login.wrongCode"));
      return;
    }
    onLoggedIn(await res.json());
  };

  return (
    <div className="space-y-2">
      {!sent ? (
        <button
          type="button"
          onClick={request}
          disabled={busy}
          className={buttonClass}
        >
          {t("login.emailMeLink")}
        </button>
      ) : (
        <form onSubmit={submitCode} className="space-y-2">
          <p role="status" className="text-sm text-stone-600">
            {t("login.checkEmail")}
          </p>
          <input
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={6}
            value={code}
            onChange={(e) => setCode(e.target.value)}
            aria-label={t("login.code")}
            placeholder={t("login.codePlaceholder")}
            className={inputClass}
          />
          <button
            type="submit"
            disabled={busy || code.trim().length !== 6}
            className={buttonClass}
          >
            {t("login.logInWithCode")}
          </button>
        </form>
      )}
      {error && (
        <p role="alert" className="text-sm text-red-600">
          {error}
        </p>
      )}
    </div>
  );
}
