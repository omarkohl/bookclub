import type { Phase } from "./types";

/** The phases of a round, in order, with what each one allows. */
export const PHASES: { value: Phase; label: string; help: string }[] = [
  {
    value: "nominating",
    label: "Nominating",
    help: "Members nominate books. They can already vote.",
  },
  {
    value: "voting",
    label: "Voting",
    help: "Nominations are frozen. Members distribute their credits.",
  },
  {
    value: "revealed",
    label: "Revealed",
    help: "Results are visible. Nominating and voting are closed.",
  },
];

/**
 * A deadline as the server sends it (club time with offset) in the form of
 * a datetime-local input: 2030-01-10T18:00.
 */
export function deadlineInputValue(d: string | null): string {
  return d ? d.slice(0, 16) : "";
}

/** A deadline for people: 2030-01-10 18:00 (Europe/Berlin). */
export function formatDeadline(d: string, timezone: string): string {
  return `${d.slice(0, 10)} ${d.slice(11, 16)} (${timezone})`;
}
