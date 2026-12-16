import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { getPathSegments } from "../api";
import type { Participant } from "../types";

type SetupInfo =
  | { kind: "bootstrap"; participants: Participant[] }
  | { kind: "reset"; participant: Participant };

const inputClass =
  "w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2";

/**
 * One-time setup link: create the first admin ("bootstrap") or set a new
 * password after `bookclub reset-login` ("reset").
 */
export function SetupPage({
  apiBase,
  token,
}: {
  apiBase: string;
  token: string;
}) {
  const [participantId, setParticipantId] = useState<number | "new">("new");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const { data: info, isLoading } = useQuery<SetupInfo | null>({
    queryKey: ["setup", token],
    queryFn: async () => {
      const res = await fetch(`${apiBase}/setup/${token}`);
      if (res.status === 404) return null;
      if (!res.ok) throw new Error("Failed to load setup link");
      return res.json();
    },
  });

  if (isLoading) {
    return <p className="py-12 text-center text-stone-500">Loading...</p>;
  }
  if (!info) {
    return (
      <div className="mx-auto max-w-md px-4 py-12 text-center">
        <h1 className="text-2xl font-bold tracking-tight">Book Club</h1>
        <p className="mt-4 text-stone-500">
          This link is not valid. It was already used or it expired.
        </p>
      </div>
    );
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    const body =
      info.kind === "reset"
        ? { password }
        : participantId === "new"
          ? { name, password }
          : { participant_id: participantId, password };
    const res = await fetch(`${apiBase}/setup/${token}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    setBusy(false);
    if (!res.ok) {
      const b = await res.json().catch(() => ({}));
      setError(b.error || "Setup failed");
      return;
    }
    // Leave the one-time link: go to the admin page or the club page.
    const club = `/${getPathSegments().clubSecret}/`;
    window.location.replace(info.kind === "bootstrap" ? `${club}admin/` : club);
  };

  return (
    <div className="mx-auto max-w-sm px-4 py-12">
      <h1 className="text-center text-2xl font-bold tracking-tight">
        Book Club
      </h1>
      <form onSubmit={submit} className="mt-6 space-y-3">
        {info.kind === "bootstrap" ? (
          <>
            <h2 className="text-center text-stone-600">
              Create the first admin
            </h2>
            {info.participants.length > 0 && (
              <select
                value={participantId}
                onChange={(e) =>
                  setParticipantId(
                    e.target.value === "new" ? "new" : Number(e.target.value),
                  )
                }
                aria-label="Who becomes admin"
                className={inputClass}
              >
                <option value="new">New participant…</option>
                {info.participants.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            )}
            {participantId === "new" && (
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Your name"
                aria-label="Your name"
                className={inputClass}
              />
            )}
          </>
        ) : (
          <h2 className="text-center text-stone-600">
            {info.participant.name}, choose a new password
          </h2>
        )}
        <input
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          placeholder="Password (at least 8 characters)"
          aria-label="Password"
          className={inputClass}
        />
        <button
          type="submit"
          disabled={
            busy ||
            password.length < 8 ||
            (info.kind === "bootstrap" &&
              participantId === "new" &&
              !name.trim())
          }
          className="w-full rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
        >
          Continue
        </button>
        {error && (
          <p role="alert" className="text-center text-sm text-red-600">
            {error}
          </p>
        )}
      </form>
    </div>
  );
}
