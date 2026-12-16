import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { LanguageSwitcher } from "./components/LanguageSwitcher";
import { getApiBase, getAdminApiBase, getPathSegments } from "./api";
import { AdminPage } from "./pages/AdminPage";
import { SetupPage } from "./pages/SetupPage";
import {
  ConfirmEmailPage,
  LoginLinkPage,
  UnsubscribePage,
} from "./pages/LinkPages";
import { UserPage } from "./pages/UserPage";
import type { Participant } from "./types";

const { clubSecret, view, token } = getPathSegments();

/** Shows the admin page only to a logged-in admin. */
function AdminGate() {
  const { t } = useTranslation();
  const { data: me, isLoading } = useQuery<Participant | null>({
    queryKey: ["me"],
    queryFn: async () => {
      const res = await fetch(`${getApiBase()}/me`);
      if (res.status === 401) return null;
      if (!res.ok) throw new Error("Failed to fetch session");
      return res.json();
    },
  });
  if (isLoading) {
    return (
      <p className="py-12 text-center text-stone-500">{t("common.loading")}</p>
    );
  }
  if (!me?.is_admin) {
    return (
      <div className="mx-auto max-w-md px-4 py-12 text-center">
        <h1 className="text-2xl font-bold tracking-tight">
          {t("app.adminTitle")}
        </h1>
        <p className="mt-4 text-stone-500">
          {me ? t("app.notAdmin", { name: me.name }) : t("app.notLoggedIn")}{" "}
          <a href="../" className="underline">
            {t("app.logInAsAdmin")}
          </a>{" "}
          {t("app.andComeBack")}
        </p>
      </div>
    );
  }
  return <AdminPage apiBase={getAdminApiBase()} />;
}

const REPO_URL = "https://github.com/omarkohl/bookclub";

function Footer() {
  const { t } = useTranslation();
  const { data } = useQuery<{ version: string; date: string }>({
    queryKey: ["version"],
    queryFn: async () => {
      const res = await fetch("/api/version");
      if (!res.ok) throw new Error("failed to fetch version");
      return res.json();
    },
    staleTime: Infinity,
  });

  return (
    <footer className="mt-12 border-t border-stone-200 py-4 text-center text-xs text-stone-400">
      {data && (
        <span>
          {data.version} &middot; {data.date} &middot;{" "}
        </span>
      )}
      <a
        href={REPO_URL}
        target="_blank"
        rel="noopener noreferrer"
        className="hover:text-stone-600"
      >
        {t("common.source")}
      </a>
    </footer>
  );
}

function App() {
  return (
    <>
      <LanguageSwitcher />
      <Main />
      <Footer />
    </>
  );
}

function Main() {
  const { t } = useTranslation();
  if (!clubSecret) {
    return (
      <div className="mx-auto max-w-md px-4 py-12 text-center">
        <h1 className="text-2xl font-bold tracking-tight">
          {t("common.appName")}
        </h1>
        <p className="mt-4 text-stone-500">{t("app.incompleteUrl")}</p>
      </div>
    );
  }

  if (token) {
    const pages = {
      setup: SetupPage,
      login: LoginLinkPage,
      "confirm-email": ConfirmEmailPage,
      unsubscribe: UnsubscribePage,
    } as const;
    const Page = pages[view as keyof typeof pages];
    return <Page apiBase={getApiBase()} token={token} />;
  }

  if (view === "admin") {
    return <AdminGate />;
  }

  return <UserPage apiBase={getApiBase()} />;
}

export default App;
