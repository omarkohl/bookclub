import { useEffect, useRef, useState } from "react";
import { clubPath } from "../api";
import { useTranslation } from "react-i18next";
import { notificationLabel } from "../notifications";

const buttonClass =
  "rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50";

function Frame({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation();
  return (
    <div className="mx-auto max-w-sm px-4 py-12 text-center">
      <h1 className="text-2xl font-bold tracking-tight">
        {t("common.appName")}
      </h1>
      <div className="mt-6 space-y-4">{children}</div>
    </div>
  );
}

/**
 * POSTs once when the page opens. Email scanners only GET the page, so
 * they cannot use the link. The ref stops a second POST in StrictMode.
 */
function usePostOnce<T>(url: string): {
  result: T | null;
  error: string;
} {
  const { t } = useTranslation();
  const started = useRef(false);
  const [result, setResult] = useState<T | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    (async () => {
      const res = await fetch(url, { method: "POST" });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        setError(body.error || t("common.somethingWrong"));
        return;
      }
      setResult(body);
    })();
  }, [url, t]);
  return { result, error };
}

/** /{club}/login/{token}: the magic link from the login email. */
export function LoginLinkPage({
  apiBase,
  token,
}: {
  apiBase: string;
  token: string;
}) {
  const { result, error } = usePostOnce<{ result: string; code?: string }>(
    `${apiBase}/login/link/${token}`,
  );
  const { t } = useTranslation();
  const [hereError, setHereError] = useState("");

  useEffect(() => {
    if (result?.result === "logged_in") window.location.replace(clubPath());
  }, [result]);

  const logInHere = async () => {
    const res = await fetch(`${apiBase}/login/link/${token}/here`, {
      method: "POST",
    });
    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      setHereError(body.error || t("login.failed"));
      return;
    }
    window.location.replace(clubPath());
  };

  if (error) {
    return (
      <Frame>
        <p role="alert" className="text-red-600">
          {error}
        </p>
        <a href={clubPath()} className="text-sm underline">
          {t("common.goToClub")}
        </a>
      </Frame>
    );
  }
  if (result?.result === "code") {
    return (
      <Frame>
        <p className="text-stone-600">{t("links.enterCode")}</p>
        <p
          aria-label={t("links.loginCode")}
          className="font-mono text-4xl font-bold tracking-widest"
        >
          {result.code}
        </p>
        <p className="text-sm text-stone-500">{t("links.staysLoggedOut")}</p>
        <button onClick={logInHere} className={buttonClass}>
          {t("links.logInHere")}
        </button>
        {hereError && (
          <p role="alert" className="text-sm text-red-600">
            {hereError}
          </p>
        )}
      </Frame>
    );
  }
  return (
    <Frame>
      <p className="text-stone-500">{t("links.loggingIn")}</p>
    </Frame>
  );
}

/** /{club}/confirm-email/{token}: the link from the confirmation email. */
export function ConfirmEmailPage({
  apiBase,
  token,
}: {
  apiBase: string;
  token: string;
}) {
  const { t } = useTranslation();
  const { result, error } = usePostOnce<{ email: string }>(
    `${apiBase}/confirm-email/${token}`,
  );
  return (
    <Frame>
      {error && (
        <p role="alert" className="text-red-600">
          {error}
        </p>
      )}
      {result && (
        <p role="status" className="text-stone-700">
          {t("links.confirmed", { email: result.email })}
        </p>
      )}
      {!error && !result && (
        <p className="text-stone-500">{t("links.confirming")}</p>
      )}
      <a href={clubPath()} className="block text-sm underline">
        {t("common.goToClub")}
      </a>
    </Frame>
  );
}

/** /{club}/unsubscribe/{token}: the link at the end of a reminder email. */
export function UnsubscribePage({
  apiBase,
  token,
}: {
  apiBase: string;
  token: string;
}) {
  const { t } = useTranslation();
  const { result, error } = usePostOnce<{ kind: string }>(
    `${apiBase}/unsubscribe/${token}`,
  );
  return (
    <Frame>
      {error && (
        <p role="alert" className="text-red-600">
          {error}
        </p>
      )}
      {result && (
        <p role="status" className="text-stone-700">
          {t("links.unsubscribed", {
            kind: notificationLabel(t, result.kind),
          })}
        </p>
      )}
      {!error && !result && (
        <p className="text-stone-500">{t("links.saving")}</p>
      )}
      <a href={clubPath()} className="block text-sm underline">
        {t("common.goToClub")}
      </a>
    </Frame>
  );
}
