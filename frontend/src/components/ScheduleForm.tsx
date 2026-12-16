import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { deadlineInputValue } from "../phases";
import type { Settings } from "../types";

const inputClass =
  "w-full min-w-0 rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2";

const labelClass =
  "col-span-2 grid grid-cols-subgrid items-center text-sm text-stone-600";

const zones: string[] =
  typeof Intl.supportedValuesOf === "function"
    ? Intl.supportedValuesOf("timeZone")
    : [];

/**
 * Admin: club time zone and phase deadlines. At a deadline the server moves
 * to the next phase; a deadline is cleared when its phase ends.
 */
export function ScheduleForm({
  apiBase,
  settings,
}: {
  apiBase: string;
  settings: Settings;
}) {
  const queryClient = useQueryClient();
  const [timezone, setTimezone] = useState(settings.timezone);
  const [nominating, setNominating] = useState(
    deadlineInputValue(settings.nominating_deadline),
  );
  const [voting, setVoting] = useState(
    deadlineInputValue(settings.voting_deadline),
  );
  const [saved, setSaved] = useState(false);

  const save = useMutation({
    mutationFn: async () => {
      const res = await fetch(`${apiBase}/schedule`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          timezone,
          nominating_deadline: nominating,
          voting_deadline: voting,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || "Failed to save the schedule");
      }
    },
    onSuccess: () => {
      setSaved(true);
      queryClient.invalidateQueries({ queryKey: ["admin", "settings"] });
    },
  });

  return (
    <form
      className="mt-4 space-y-2"
      onSubmit={(e) => {
        e.preventDefault();
        setSaved(false);
        save.mutate();
      }}
    >
      <h3 className="text-sm font-medium text-stone-700">Deadlines</h3>
      <p className="text-xs text-stone-500">
        Optional. At a deadline the phase changes by itself. Times are in the
        club time zone.
      </p>
      {/* Labels in one column, so that all fields start at the same x. */}
      <div className="grid max-w-md grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-2">
        <label className={labelClass}>
          <span>Time zone</span>
          <input
            list="timezones"
            value={timezone}
            onChange={(e) => setTimezone(e.target.value)}
            className={inputClass}
          />
          <datalist id="timezones">
            {zones.map((z) => (
              <option key={z} value={z} />
            ))}
          </datalist>
        </label>
        <label className={labelClass}>
          <span>Nominating ends</span>
          <input
            type="datetime-local"
            value={nominating}
            onChange={(e) => setNominating(e.target.value)}
            className={inputClass}
          />
        </label>
        <label className={labelClass}>
          <span>Voting ends</span>
          <input
            type="datetime-local"
            value={voting}
            onChange={(e) => setVoting(e.target.value)}
            className={inputClass}
          />
        </label>
      </div>
      <button
        type="submit"
        disabled={save.isPending}
        className="rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
      >
        Save deadlines
      </button>
      {save.isError && (
        <p role="alert" className="text-sm text-red-600">
          {save.error.message}
        </p>
      )}
      {saved && (
        <p role="status" className="text-sm text-green-700">
          Deadlines saved.
        </p>
      )}
    </form>
  );
}
