import { useQuery } from "@tanstack/react-query";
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
    return <p className="py-12 text-center text-stone-500">Loading...</p>;
  }
  if (!me?.is_admin) {
    return (
      <div className="mx-auto max-w-md px-4 py-12 text-center">
        <h1 className="text-2xl font-bold tracking-tight">Book Club Admin</h1>
        <p className="mt-4 text-stone-500">
          {me ? `${me.name} is not an admin.` : "You are not logged in."}{" "}
          <a href="../" className="underline">
            Log in as an admin
          </a>{" "}
          and come back.
        </p>
      </div>
    );
  }
  return <AdminPage apiBase={getAdminApiBase()} />;
}

const REPO_URL = "https://github.com/omarkohl/bookclub";

function Footer() {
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
        source
      </a>
    </footer>
  );
}

function App() {
  if (!clubSecret) {
    return (
      <div className="mx-auto max-w-md px-4 py-12 text-center">
        <h1 className="text-2xl font-bold tracking-tight">Book Club</h1>
        <p className="mt-4 text-stone-500">
          This URL is incomplete. You need a club link to access this app.
        </p>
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
    return (
      <>
        <Page apiBase={getApiBase()} token={token} />
        <Footer />
      </>
    );
  }

  if (view === "admin") {
    return (
      <>
        <AdminGate />
        <Footer />
      </>
    );
  }

  return (
    <>
      <UserPage apiBase={getApiBase()} />
      <Footer />
    </>
  );
}

export default App;
