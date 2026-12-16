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
