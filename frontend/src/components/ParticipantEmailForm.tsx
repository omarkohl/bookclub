import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { Participant } from "../types";

/** An admin sets or removes the email address of a participant. */
export function ParticipantEmailForm({
  apiBase,
  participant,
  emailEnabled,
  onDone,
}: {
  apiBase: string;
  participant: Participant;
  /** Without email the server cannot send a confirmation link. */
  emailEnabled: boolean;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const { id, name } = participant;
  const [email, setEmail] = useState(
    participant.pending_email ?? participant.email ?? "",
  );
  const [confirm, setConfirm] = useState(emailEnabled);
  const unchanged =
    !participant.pending_email && email.trim() === participant.email;

  const save = useMutation({
    mutationFn: async (body: {
      email: string;
      skip_confirmation?: boolean;
    }) => {
      const res = await fetch(`${apiBase}/participants/${id}/email`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      if (!res.ok) {
        const b = await res.json().catch(() => ({}));
        throw new Error(b.error || t("admin.failed"));
      }
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin", "participants"] });
      onDone();
    },
  });

  return (
    <form
      className="mt-2 space-y-3 rounded-lg bg-stone-50 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ email: email.trim(), skip_confirmation: !confirm });
      }}
    >
      <input
        type="email"
        autoFocus
        autoComplete="off"
        value={email}
        onChange={(e) => setEmail(e.target.value)}
        placeholder="name@example.com"
        aria-label={t("admin.emailOf", { name })}
        className="w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
      />
      {emailEnabled && (
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={confirm}
            onChange={(e) => setConfirm(e.target.checked)}
          />
          {t("admin.sendConfirmation")}
        </label>
      )}
      <p className="text-xs text-stone-500">
        {confirm
          ? t("admin.confirmationHint", { name })
          : t("admin.noConfirmationHint", { name })}
      </p>
      <div className="flex flex-wrap gap-2">
        <button
          type="submit"
          disabled={!email.trim() || unchanged || save.isPending}
          className="rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
        >
          {confirm ? t("admin.sendLink") : t("common.save")}
        </button>
        <button
          type="button"
          onClick={onDone}
          className="rounded-lg px-3 py-2 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
        >
          {t("common.cancel")}
        </button>
        {(participant.email || participant.pending_email) && (
          <button
            type="button"
            onClick={() => {
              if (window.confirm(t("admin.removeEmailConfirm", { name })))
                save.mutate({ email: "" });
            }}
            disabled={save.isPending}
            className="rounded-lg px-3 py-2 text-sm text-red-600 transition-colors hover:bg-red-50 focus:outline-none focus:ring-2 focus:ring-red-300 focus:ring-offset-2 disabled:opacity-50"
          >
            {t("account.removeEmail")}
          </button>
        )}
      </div>
      {save.isError && (
        <p role="alert" className="text-sm text-red-600">
          {save.error.message}
        </p>
      )}
    </form>
  );
}
