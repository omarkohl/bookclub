import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Trans, useTranslation } from "react-i18next";
import type {
  Participant,
  Book,
  Settings,
  ParticipantStat,
  Phase,
  BookScore,
} from "../types";
import { getApiBase } from "../api";
import { PHASES } from "../phases";
import { ScheduleForm } from "../components/ScheduleForm";
import { BookCard } from "../components/BookCard";
import { BookEditForm } from "../components/BookEditForm";
import { ParticipantEmailForm } from "../components/ParticipantEmailForm";
import {
  PencilIcon,
  TrashIcon,
  ArchiveIcon,
  StarIcon,
  CheckIcon,
  XIcon,
  PlusIcon,
} from "../components/Icons";

export function AdminPage({ apiBase }: { apiBase: string }) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [newName, setNewName] = useState("");
  const [testEmailTo, setTestEmailTo] = useState("");
  const [emailFormId, setEmailFormId] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [budgetInput, setBudgetInput] = useState("");
  const [backlogSearch, setBacklogSearch] = useState("");
  const [editingBookId, setEditingBookId] = useState<number | null>(null);
  const [nominatingBookId, setNominatingBookId] = useState<number | null>(null);
  const [nominateUserId, setNominateUserId] = useState<number | null>(null);
  const [expandedBookId, setExpandedBookId] = useState<number | null>(null);
  const [showAddBacklog, setShowAddBacklog] = useState(false);
  const [addTitle, setAddTitle] = useState("");
  const [addAuthors, setAddAuthors] = useState("");
  const [addDescription, setAddDescription] = useState("");
  const [addLink, setAddLink] = useState("");
  const [budgetConfirm, setBudgetConfirm] = useState<{
    budget: number;
    affectedUsers: number;
  } | null>(null);

  const { data: settings } = useQuery<Settings>({
    queryKey: ["admin", "settings"],
    queryFn: async () => {
      const res = await fetch(`${apiBase}/settings`);
      if (!res.ok) throw new Error("Failed to fetch settings");
      return res.json();
    },
  });

  const archiveBook = async (id: number) => {
    const res = await fetch(`${apiBase}/books/${id}/archive`, {
      method: "POST",
    });
    if (!res.ok) throw new Error("Failed to archive book");
  };

  // A new round after the reveal: the club probably reads the winner now, so
  // offer to archive it. This must happen while its votes still exist.
  const offerToArchiveWinners = async () => {
    const [scoresRes, booksRes] = await Promise.all([
      fetch(`${getApiBase()}/scores`),
      fetch(`${apiBase}/books`),
    ]);
    if (!scoresRes.ok || !booksRes.ok) {
      throw new Error("Failed to find the winning book");
    }
    const scores: BookScore[] = await scoresRes.json();
    const nominated = ((await booksRes.json()) as Book[]).filter(
      (b) => b.status === "nominated",
    );
    const scoreOf = (b: Book) =>
      scores.find((s) => s.book_id === b.id)?.score ?? 0;
    const best = Math.max(0, ...nominated.map(scoreOf));
    // With a tie, ask for each: the group decides which one it reads.
    for (const book of nominated) {
      if (
        best > 0 &&
        scoreOf(book) === best &&
        window.confirm(t("archive.confirmWinner", { title: book.title }))
      ) {
        await archiveBook(book.id);
      }
    }
  };

  const setPhaseMutation = useMutation({
    mutationFn: async (phase: Phase) => {
      if (phase === "nominating" && settings?.phase === "revealed") {
        await offerToArchiveWinners();
      }
      const res = await fetch(`${apiBase}/phase`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ phase }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || "Failed to change the phase");
      }
      return res.json();
    },
    // Also after an error: a book may be archived already.
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "settings"] });
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
    },
  });

  const requireLoginMethodMutation = useMutation({
    mutationFn: async (required: boolean) => {
      const res = await fetch(`${apiBase}/settings`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...settings, require_login_method: required }),
      });
      if (!res.ok) throw new Error("Failed to update settings");
      return res.json();
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "settings"] });
    },
  });

  const testEmailMutation = useMutation({
    mutationFn: async (to: string) => {
      const res = await fetch(`${apiBase}/test-email`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ to }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || t("admin.failed"));
      }
    },
  });

  const setAdminMutation = useMutation({
    mutationFn: async ({ id, isAdmin }: { id: number; isAdmin: boolean }) => {
      const res = await fetch(`${apiBase}/participants/${id}/admin`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ is_admin: isAdmin }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || t("admin.failed"));
      }
    },
    onSuccess: () => {
      setError("");
      queryClient.invalidateQueries({ queryKey: ["admin", "participants"] });
      queryClient.invalidateQueries({ queryKey: ["me"] });
    },
    onError: (err: Error) => setError(err.message),
  });

  const clearPasswordMutation = useMutation({
    mutationFn: async (id: number) => {
      const res = await fetch(`${apiBase}/participants/${id}/clear-password`, {
        method: "POST",
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || "Failed to clear password");
      }
    },
    onSuccess: () => {
      setError("");
      queryClient.invalidateQueries({ queryKey: ["admin", "participants"] });
    },
    onError: (err: Error) => setError(err.message),
  });

  const previewBudgetMutation = useMutation({
    mutationFn: async (newBudget: number) => {
      const res = await fetch(
        `${apiBase}/settings/budget-preview?budget=${newBudget}`,
      );
      if (!res.ok) throw new Error("Failed to preview budget change");
      return res.json() as Promise<{ affected_users: number }>;
    },
    onSuccess: (data, newBudget) => {
      if (data.affected_users > 0) {
        setBudgetConfirm({
          budget: newBudget,
          affectedUsers: data.affected_users,
        });
      } else {
        applyBudgetMutation.mutate(newBudget);
      }
    },
  });

  const applyBudgetMutation = useMutation({
    mutationFn: async (newBudget: number) => {
      const res = await fetch(`${apiBase}/settings`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          ...settings,
          credit_budget: newBudget,
        }),
      });
      if (!res.ok) throw new Error("Failed to update budget");
      return res.json();
    },
    onSuccess: () => {
      setBudgetInput("");
      setBudgetConfirm(null);
      queryClient.invalidateQueries({ queryKey: ["admin", "settings"] });
    },
  });

  const { data: participants = [], isLoading } = useQuery<Participant[]>({
    queryKey: ["admin", "participants"],
    queryFn: async () => {
      const res = await fetch(`${apiBase}/participants`);
      if (!res.ok) throw new Error("Failed to fetch participants");
      return res.json();
    },
  });

  const { data: books = [] } = useQuery<Book[]>({
    queryKey: ["admin", "books"],
    queryFn: async () => {
      const res = await fetch(`${apiBase}/books`);
      if (!res.ok) throw new Error("Failed to fetch books");
      return res.json();
    },
  });

  const { data: participantStats = [] } = useQuery<ParticipantStat[]>({
    queryKey: ["admin", "participant-stats"],
    queryFn: async () => {
      const res = await fetch(`${apiBase}/participant-stats`);
      if (!res.ok) throw new Error("Failed to fetch participant stats");
      return res.json();
    },
  });

  const createMutation = useMutation({
    mutationFn: async (name: string) => {
      const res = await fetch(`${apiBase}/participants`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name }),
      });
      if (!res.ok) {
        const data = await res.json();
        throw new Error(data.error || t("admin.failed"));
      }
      return res.json();
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "participants"] });
      queryClient.invalidateQueries({
        queryKey: ["admin", "participant-stats"],
      });
      setNewName("");
      setError("");
    },
    onError: (err: Error) => {
      setError(err.message);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: number) => {
      const res = await fetch(`${apiBase}/participants/${id}`, {
        method: "DELETE",
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || "Failed to delete participant");
      }
    },
    onError: (err: Error) => setError(err.message),
    onSuccess: () => {
      setError("");
      queryClient.invalidateQueries({ queryKey: ["admin", "participants"] });
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
      queryClient.invalidateQueries({
        queryKey: ["admin", "participant-stats"],
      });
    },
  });

  const deleteBookMutation = useMutation({
    mutationFn: async (id: number) => {
      const res = await fetch(`${apiBase}/books/${id}`, {
        method: "DELETE",
      });
      if (!res.ok) throw new Error("Failed to delete book");
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
      queryClient.invalidateQueries({
        queryKey: ["admin", "participant-stats"],
      });
    },
  });

  const moveToBacklogMutation = useMutation({
    mutationFn: async (id: number) => {
      const res = await fetch(`${apiBase}/books/${id}/move-to-backlog`, {
        method: "POST",
      });
      if (!res.ok) throw new Error("Failed to move to backlog");
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
      queryClient.invalidateQueries({
        queryKey: ["admin", "participant-stats"],
      });
    },
  });

  const editBookMutation = useMutation({
    mutationFn: async ({
      bookId,
      data,
    }: {
      bookId: number;
      data: {
        title: string;
        authors: string;
        description: string;
        link: string;
      };
    }) => {
      const res = await fetch(`${apiBase}/books/${bookId}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
      });
      if (!res.ok) {
        const body = await res.json();
        throw new Error(body.error || "Failed to update book");
      }
      return res.json();
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
      setEditingBookId(null);
    },
  });

  const nominateForUserMutation = useMutation({
    mutationFn: async ({
      bookId,
      participantId,
    }: {
      bookId: number;
      participantId: number;
    }) => {
      const res = await fetch(`${apiBase}/books/nominate-for-user`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          book_id: bookId,
          participant_id: participantId,
        }),
      });
      if (!res.ok) {
        const body = await res.json();
        throw new Error(body.error || "Failed to nominate");
      }
      return res.json();
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
      queryClient.invalidateQueries({
        queryKey: ["admin", "participant-stats"],
      });
      setNominatingBookId(null);
      setNominateUserId(null);
    },
  });

  const addBacklogMutation = useMutation({
    mutationFn: async (data: {
      title: string;
      authors: string;
      description: string;
      link: string;
    }) => {
      const res = await fetch(`${apiBase}/backlog`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
      });
      if (!res.ok) {
        const body = await res.json();
        throw new Error(body.error || "Failed to add to backlog");
      }
      return res.json();
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
      setAddTitle("");
      setAddAuthors("");
      setAddDescription("");
      setAddLink("");
      setShowAddBacklog(false);
    },
  });

  const handleAddBacklog = (e: React.FormEvent) => {
    e.preventDefault();
    const t = addTitle.trim();
    const a = addAuthors.trim();
    if (!t || !a) return;
    addBacklogMutation.mutate({
      title: t,
      authors: a,
      description: addDescription.trim(),
      link: addLink.trim(),
    });
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const name = newName.trim();
    if (!name) return;
    createMutation.mutate(name);
  };

  const archiveMutation = useMutation({
    mutationFn: archiveBook,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "books"] });
    },
  });

  const archiveButton = (book: Book) => (
    <button
      onClick={() => {
        if (
          window.confirm(t("archive.confirmArchive", { title: book.title }))
        ) {
          archiveMutation.mutate(book.id);
        }
      }}
      disabled={archiveMutation.isPending}
      aria-label={t("archive.archiveNamed", { title: book.title })}
      className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
    >
      <CheckIcon /> {t("archive.archive")}
    </button>
  );

  const handleDeleteBook = (id: number) => {
    if (!window.confirm(t("common.confirmDeleteBook"))) return;
    deleteBookMutation.mutate(id);
  };

  const nominatedBooks = books.filter((b) => b.status === "nominated");
  const backlogBooks = books.filter((b) => b.status === "backlog");
  const archivedBooks = books.filter((b) => b.status === "archived");
  const filteredBacklog = (() => {
    if (!backlogSearch.trim()) return backlogBooks;
    const q = backlogSearch.toLowerCase();
    return backlogBooks.filter(
      (b) =>
        b.title.toLowerCase().includes(q) ||
        b.authors.toLowerCase().includes(q) ||
        (b.description?.toLowerCase().includes(q) ?? false),
    );
  })();
  const participantMap = new Map(participants.map((p) => [p.id, p.name]));

  const toggleExpanded = (bookId: number) =>
    setExpandedBookId(expandedBookId === bookId ? null : bookId);

  return (
    <div className="mx-auto max-w-2xl px-4 pb-8 pt-2">
      <a
        href="../"
        className="-ml-2.5 inline-block rounded-md px-2.5 py-2 text-sm font-medium text-stone-600 transition-colors hover:bg-stone-200 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
      >
        ← {t("admin.backToClub")}
      </a>

      {settings && (
        <section className="mt-8">
          <h2 className="text-lg font-semibold">{t("admin.phase")}</h2>
          <div
            role="group"
            aria-label={t("admin.phase")}
            className="mt-3 inline-flex rounded-lg border border-stone-300 bg-white p-0.5"
          >
            {PHASES.map((p) => (
              <button
                key={p}
                onClick={() => setPhaseMutation.mutate(p)}
                disabled={setPhaseMutation.isPending}
                aria-pressed={settings.phase === p}
                className={`rounded-md px-3 py-1.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-stone-400 disabled:opacity-50 ${
                  settings.phase === p
                    ? "bg-stone-900 text-white"
                    : "text-stone-600 hover:bg-stone-100"
                }`}
              >
                {t(`phase.${p}`)}
              </button>
            ))}
          </div>
          <p className="mt-2 text-xs text-stone-500">
            {t(`phase.adminHelp.${settings.phase}`)}
          </p>
          {setPhaseMutation.isError && (
            <p role="alert" className="mt-2 text-sm text-red-600">
              {setPhaseMutation.error.message}
            </p>
          )}

          <ScheduleForm
            key={settings.phase_change_id}
            apiBase={apiBase}
            settings={settings}
          />

          <div className="mt-4">
            <label className="text-sm text-stone-500">
              {t("admin.creditBudget")}{" "}
              <span className="font-medium text-stone-900">
                {settings.credit_budget}
              </span>
            </label>
            <div className="mt-2 flex gap-2">
              <input
                type="number"
                min={1}
                value={budgetInput}
                onChange={(e) => setBudgetInput(e.target.value)}
                placeholder={t("admin.newBudget")}
                aria-label={t("admin.newBudgetLabel")}
                className="w-32 rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
              />
              <button
                onClick={() => {
                  const val = parseInt(budgetInput, 10);
                  if (val > 0) previewBudgetMutation.mutate(val);
                }}
                disabled={
                  !budgetInput ||
                  parseInt(budgetInput, 10) <= 0 ||
                  previewBudgetMutation.isPending ||
                  applyBudgetMutation.isPending
                }
                className="rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
              >
                {t("admin.update")}
              </button>
            </div>
            {budgetConfirm && (
              <div className="mt-3 rounded-lg border border-amber-300 bg-amber-50 p-3">
                <p className="text-sm text-amber-800">
                  <Trans
                    i18nKey="admin.budgetWarning"
                    count={budgetConfirm.affectedUsers}
                    values={{ budget: budgetConfirm.budget }}
                    components={{ strong: <strong /> }}
                  />
                </p>
                <div className="mt-2 flex gap-2">
                  <button
                    onClick={() =>
                      applyBudgetMutation.mutate(budgetConfirm.budget)
                    }
                    disabled={applyBudgetMutation.isPending}
                    className="rounded-md bg-amber-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-amber-700 disabled:opacity-50"
                  >
                    {t("common.confirm")}
                  </button>
                  <button
                    onClick={() => setBudgetConfirm(null)}
                    className="rounded-md px-3 py-1.5 text-sm text-stone-600 transition-colors hover:bg-stone-100"
                  >
                    {t("common.cancel")}
                  </button>
                </div>
              </div>
            )}
          </div>
        </section>
      )}

      {participantStats.length > 0 && settings && (
        <section className="mt-8">
          <h2 className="text-lg font-semibold">{t("admin.status")}</h2>
          <ul className="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-200 bg-white">
            {participantStats.map((s) => {
              const missingNomination = !s.has_nomination;
              const creditsRemaining = s.credits_used < settings.credit_budget;
              return (
                <li
                  key={s.id}
                  className="flex items-center justify-between gap-3 px-4 py-3"
                >
                  <span className="min-w-0 text-sm font-medium wrap-anywhere">
                    {s.name}
                  </span>
                  <div className="flex shrink-0 flex-col items-end gap-x-3 gap-y-0.5 text-xs sm:flex-row sm:items-center">
                    <span
                      className={
                        creditsRemaining
                          ? "font-medium text-amber-600"
                          : "text-stone-500"
                      }
                    >
                      {t("admin.creditsOf", {
                        used: s.credits_used,
                        budget: settings.credit_budget,
                      })}
                    </span>
                    <span
                      className={
                        missingNomination
                          ? "text-right font-medium text-amber-600 sm:w-32"
                          : "text-right text-stone-500 sm:w-32"
                      }
                    >
                      {missingNomination
                        ? t("admin.noNomination")
                        : t("admin.nominated")}
                    </span>
                  </div>
                </li>
              );
            })}
          </ul>
        </section>
      )}

      {settings && (
        <section className="mt-8">
          <h2 className="text-lg font-semibold">{t("admin.login")}</h2>
          <label className="mt-3 flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={settings.require_login_method}
              onChange={(e) =>
                requireLoginMethodMutation.mutate(e.target.checked)
              }
              disabled={requireLoginMethodMutation.isPending}
            />
            {t("admin.requirePassword")}
          </label>
          <p className="mt-1 text-xs text-stone-500">
            {t("admin.requirePasswordHint")}
          </p>
        </section>
      )}

      {settings && (
        <section className="mt-8">
          <h2 className="text-lg font-semibold">{t("admin.email")}</h2>
          {settings.email_enabled ? (
            <form
              className="mt-3 flex gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                testEmailMutation.mutate(testEmailTo.trim());
              }}
            >
              <input
                type="email"
                value={testEmailTo}
                onChange={(e) => setTestEmailTo(e.target.value)}
                placeholder="you@example.com"
                aria-label={t("admin.testAddress")}
                className="min-w-0 flex-1 rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
              />
              <button
                type="submit"
                disabled={!testEmailTo.trim() || testEmailMutation.isPending}
                className="rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
              >
                {t("admin.sendTest")}
              </button>
            </form>
          ) : (
            <p className="mt-3 text-sm text-stone-500">
              <Trans i18nKey="admin.emailOff" components={{ code: <code /> }} />
            </p>
          )}
          {testEmailMutation.isSuccess && (
            <p role="status" className="mt-2 text-sm text-green-700">
              {t("admin.testSent")}
            </p>
          )}
          {testEmailMutation.isError && (
            <p role="alert" className="mt-2 text-sm text-red-600">
              {testEmailMutation.error.message}
            </p>
          )}
        </section>
      )}

      <section className="mt-8">
        <h2 className="text-lg font-semibold">{t("admin.participants")}</h2>

        <form onSubmit={handleSubmit} className="mt-4 flex gap-2">
          <input
            type="text"
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder={t("admin.participantName")}
            maxLength={100}
            aria-label={t("admin.participantName")}
            className="min-w-0 flex-1 rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
          />
          <button
            type="submit"
            disabled={createMutation.isPending}
            className="rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
          >
            {t("admin.add")}
          </button>
        </form>
        {error && (
          <p role="alert" className="mt-2 text-sm text-red-600">
            {error}
          </p>
        )}

        {isLoading && (
          <p className="mt-4 text-sm text-stone-500">{t("common.loading")}</p>
        )}

        {participants.length === 0 && !isLoading ? (
          <p className="mt-4 text-sm text-stone-500">
            {t("admin.noParticipants")}
          </p>
        ) : (
          <ul className="mt-4 divide-y divide-stone-200 rounded-lg border border-stone-200 bg-white">
            {participants.map((p) => (
              <li key={p.id} className="px-4 py-3">
                <div className="text-sm font-medium wrap-anywhere">
                  {p.name}
                  {p.is_admin && (
                    <span className="ml-2 rounded bg-stone-100 px-1.5 py-0.5 text-xs text-stone-600">
                      {t("admin.adminBadge")}
                    </span>
                  )}
                  {p.email && (
                    <span className="block text-xs font-normal text-stone-500">
                      {p.email}
                    </span>
                  )}
                  {p.pending_email && (
                    <span className="block text-xs font-normal text-stone-500">
                      {p.pending_email}{" "}
                      <span className="text-amber-600">
                        {t("admin.notConfirmed")}
                      </span>
                    </span>
                  )}
                </div>
                <div className="-mx-2 mt-1 flex flex-wrap items-center">
                  <button
                    onClick={() =>
                      setAdminMutation.mutate({
                        id: p.id,
                        isAdmin: !p.is_admin,
                      })
                    }
                    disabled={setAdminMutation.isPending}
                    aria-label={t(
                      p.is_admin
                        ? "admin.removeAdminOf"
                        : "admin.makeAdminNamed",
                      { name: p.name },
                    )}
                    className="rounded-md px-2 py-2 text-sm text-stone-500 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
                  >
                    {p.is_admin ? t("admin.removeAdmin") : t("admin.makeAdmin")}
                  </button>
                  {(settings?.email_enabled || p.email) && (
                    <button
                      onClick={() =>
                        setEmailFormId(emailFormId === p.id ? null : p.id)
                      }
                      aria-expanded={emailFormId === p.id}
                      aria-label={t("admin.setEmailOf", { name: p.name })}
                      className="rounded-md px-2 py-2 text-sm text-stone-500 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
                    >
                      {t("admin.emailButton")}
                    </button>
                  )}
                  {p.has_password && (
                    <button
                      onClick={() => {
                        if (
                          window.confirm(
                            t("admin.clearPasswordConfirm", { name: p.name }),
                          )
                        )
                          clearPasswordMutation.mutate(p.id);
                      }}
                      disabled={clearPasswordMutation.isPending}
                      aria-label={t("admin.clearPasswordOf", { name: p.name })}
                      className="rounded-md px-2 py-2 text-sm text-stone-500 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
                    >
                      {t("admin.clearPassword")}
                    </button>
                  )}
                  <button
                    onClick={() => {
                      if (
                        window.confirm(
                          t("admin.deleteConfirm", { name: p.name }),
                        )
                      )
                        deleteMutation.mutate(p.id);
                    }}
                    disabled={deleteMutation.isPending}
                    aria-label={t("admin.deleteNamed", { name: p.name })}
                    className="inline-flex items-center gap-1 rounded-md px-2 py-2 text-sm text-red-400 transition-colors hover:bg-red-50 focus:outline-none focus:ring-2 focus:ring-red-300 focus:ring-offset-2 disabled:opacity-50"
                  >
                    <TrashIcon /> {t("common.delete")}
                  </button>
                </div>
                {emailFormId === p.id && (
                  <ParticipantEmailForm
                    apiBase={apiBase}
                    participant={p}
                    emailEnabled={!!settings?.email_enabled}
                    onDone={() => setEmailFormId(null)}
                  />
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="mt-8">
        <h2 className="text-lg font-semibold">{t("admin.nominatedBooks")}</h2>
        {nominatedBooks.length === 0 ? (
          <p className="mt-4 text-sm text-stone-500">
            {t("admin.noNominations")}
          </p>
        ) : (
          <ul className="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-200 bg-white">
            {nominatedBooks.map((book) =>
              editingBookId === book.id ? (
                <li key={book.id} className="px-4 py-3">
                  <BookEditForm
                    book={book}
                    onSave={(data) =>
                      editBookMutation.mutate({ bookId: book.id, data })
                    }
                    onCancel={() => setEditingBookId(null)}
                    isPending={editBookMutation.isPending}
                  />
                </li>
              ) : (
                <li key={book.id} className="px-4 py-3">
                  <BookCard
                    book={book}
                    expanded={expandedBookId === book.id}
                    onToggle={() => toggleExpanded(book.id)}
                    meta={
                      book.nominated_by ? (
                        <p className="text-xs text-stone-500">
                          {t("common.nominatedBy", {
                            name:
                              participantMap.get(book.nominated_by) ??
                              t("common.unknown"),
                          })}
                        </p>
                      ) : undefined
                    }
                    actions={
                      <>
                        <button
                          onClick={() => setEditingBookId(book.id)}
                          aria-label={t("book.editNamed", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
                        >
                          <PencilIcon /> {t("common.edit")}
                        </button>
                        <button
                          onClick={() => moveToBacklogMutation.mutate(book.id)}
                          disabled={moveToBacklogMutation.isPending}
                          aria-label={t("book.moveNamedToBacklog", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
                        >
                          <ArchiveIcon /> {t("common.moveToBacklog")}
                        </button>
                        {archiveButton(book)}
                        <button
                          onClick={() => handleDeleteBook(book.id)}
                          disabled={deleteBookMutation.isPending}
                          aria-label={t("book.deleteNamed", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-red-400 transition-colors hover:bg-red-50 focus:outline-none focus:ring-2 focus:ring-red-300 focus:ring-offset-2 disabled:opacity-50"
                        >
                          <TrashIcon /> {t("common.delete")}
                        </button>
                      </>
                    }
                  />
                </li>
              ),
            )}
          </ul>
        )}
      </section>

      <section className="mt-8">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">{t("admin.backlog")}</h2>
          <button
            onClick={() => setShowAddBacklog(!showAddBacklog)}
            className="inline-flex items-center gap-1 rounded-md px-3 py-1.5 text-sm font-medium text-stone-600 transition-colors hover:bg-stone-200 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
          >
            {showAddBacklog ? (
              <>
                <XIcon /> {t("common.cancel")}
              </>
            ) : (
              <>
                <PlusIcon /> {t("common.addBook")}
              </>
            )}
          </button>
        </div>

        {showAddBacklog && (
          <form onSubmit={handleAddBacklog} className="mt-3 space-y-3">
            <input
              type="text"
              value={addTitle}
              onChange={(e) => setAddTitle(e.target.value)}
              placeholder={t("book.title")}
              maxLength={500}
              aria-label={t("book.backlogTitle")}
              className="w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
            />
            <input
              type="text"
              value={addAuthors}
              onChange={(e) => setAddAuthors(e.target.value)}
              placeholder={t("book.authors")}
              maxLength={500}
              aria-label={t("book.backlogAuthors")}
              className="w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
            />
            <textarea
              value={addDescription}
              onChange={(e) => setAddDescription(e.target.value)}
              placeholder={t("book.descriptionOptional")}
              maxLength={5000}
              aria-label={t("book.backlogDescription")}
              rows={2}
              className="w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
            />
            <input
              type="url"
              value={addLink}
              onChange={(e) => setAddLink(e.target.value)}
              placeholder={t("book.linkOptional")}
              maxLength={2000}
              aria-label={t("book.backlogLink")}
              className="w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
            />
            <button
              type="submit"
              disabled={addBacklogMutation.isPending}
              className="inline-flex items-center gap-1.5 rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
            >
              <PlusIcon /> {t("common.addToBacklog")}
            </button>
          </form>
        )}

        {backlogBooks.length > 0 && (
          <input
            type="text"
            value={backlogSearch}
            onChange={(e) => setBacklogSearch(e.target.value)}
            placeholder={t("backlog.search")}
            aria-label={t("backlog.searchLabel")}
            className="mt-3 w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
          />
        )}
        {filteredBacklog.length === 0 ? (
          <p className="mt-4 text-sm text-stone-500">
            {backlogBooks.length === 0
              ? t("backlog.empty")
              : t("backlog.noMatches")}
          </p>
        ) : (
          <ul className="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-200 bg-white">
            {filteredBacklog.map((book) =>
              editingBookId === book.id ? (
                <li key={book.id} className="px-4 py-3">
                  <BookEditForm
                    book={book}
                    onSave={(data) =>
                      editBookMutation.mutate({ bookId: book.id, data })
                    }
                    onCancel={() => setEditingBookId(null)}
                    isPending={editBookMutation.isPending}
                  />
                </li>
              ) : nominatingBookId === book.id ? (
                <li key={book.id} className="px-4 py-3">
                  <div>
                    <p className="text-sm font-medium">{book.title}</p>
                    <p className="text-xs text-stone-500">{book.authors}</p>
                  </div>
                  <div className="mt-2 flex flex-wrap items-center gap-2">
                    <select
                      value={nominateUserId ?? ""}
                      onChange={(e) =>
                        setNominateUserId(
                          e.target.value ? Number(e.target.value) : null,
                        )
                      }
                      aria-label={t("admin.selectParticipant")}
                      className="rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
                    >
                      <option value="">
                        {t("admin.selectParticipantOption")}
                      </option>
                      {participants.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.name}
                        </option>
                      ))}
                    </select>
                    <button
                      onClick={() => {
                        if (nominateUserId) {
                          nominateForUserMutation.mutate({
                            bookId: book.id,
                            participantId: nominateUserId,
                          });
                        }
                      }}
                      disabled={
                        !nominateUserId || nominateForUserMutation.isPending
                      }
                      className="inline-flex items-center gap-1 rounded-lg bg-stone-900 px-3 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
                    >
                      <CheckIcon /> {t("common.confirm")}
                    </button>
                    <button
                      onClick={() => {
                        setNominatingBookId(null);
                        setNominateUserId(null);
                      }}
                      className="inline-flex items-center gap-1 rounded-md px-3 py-2 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
                    >
                      <XIcon /> {t("common.cancel")}
                    </button>
                  </div>
                </li>
              ) : (
                <li key={book.id} className="px-4 py-3">
                  <BookCard
                    book={book}
                    expanded={expandedBookId === book.id}
                    onToggle={() => toggleExpanded(book.id)}
                    actions={
                      <>
                        <button
                          onClick={() => setEditingBookId(book.id)}
                          aria-label={t("book.editNamed", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
                        >
                          <PencilIcon /> {t("common.edit")}
                        </button>
                        <button
                          onClick={() => setNominatingBookId(book.id)}
                          aria-label={t("book.nominateNamed", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm font-medium text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
                        >
                          <StarIcon /> {t("common.nominate")}
                        </button>
                        {archiveButton(book)}
                        <button
                          onClick={() => handleDeleteBook(book.id)}
                          disabled={deleteBookMutation.isPending}
                          aria-label={t("book.deleteNamed", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-red-400 transition-colors hover:bg-red-50 focus:outline-none focus:ring-2 focus:ring-red-300 focus:ring-offset-2 disabled:opacity-50"
                        >
                          <TrashIcon /> {t("common.delete")}
                        </button>
                      </>
                    }
                  />
                </li>
              ),
            )}
          </ul>
        )}
      </section>

      {archivedBooks.length > 0 && (
        <section className="mt-8">
          <h2 className="text-lg font-semibold">{t("archive.heading")}</h2>
          <ul className="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-200 bg-white">
            {archivedBooks.map((book) => (
              <li key={book.id} className="px-4 py-3">
                {editingBookId === book.id ? (
                  <BookEditForm
                    book={book}
                    onSave={(data) =>
                      editBookMutation.mutate({ bookId: book.id, data })
                    }
                    onCancel={() => setEditingBookId(null)}
                    isPending={editBookMutation.isPending}
                  />
                ) : (
                  <BookCard
                    book={book}
                    expanded={expandedBookId === book.id}
                    onToggle={() => toggleExpanded(book.id)}
                    actions={
                      <>
                        <button
                          onClick={() => setEditingBookId(book.id)}
                          aria-label={t("book.editNamed", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
                        >
                          <PencilIcon /> {t("common.edit")}
                        </button>
                        <button
                          onClick={() => {
                            if (
                              window.confirm(
                                t("archive.confirmDeleteBook", {
                                  title: book.title,
                                }),
                              )
                            ) {
                              deleteBookMutation.mutate(book.id);
                            }
                          }}
                          disabled={deleteBookMutation.isPending}
                          aria-label={t("book.deleteNamed", {
                            title: book.title,
                          })}
                          className="inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-red-400 transition-colors hover:bg-red-50 focus:outline-none focus:ring-2 focus:ring-red-300 focus:ring-offset-2 disabled:opacity-50"
                        >
                          <TrashIcon /> {t("common.delete")}
                        </button>
                      </>
                    }
                  />
                )}
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
