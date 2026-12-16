/** What each kind of reminder email is about. */
export const NOTIFICATION_LABELS: Record<string, string> = {
  nominating_started: "Nominations open (a new round starts)",
  nominating_reminder:
    "Reminder 24 hours before nominations close, if you have not nominated",
  voting_started: "Voting starts",
  voting_reminder:
    "Reminder 24 hours before voting ends, if you have credits left",
  revealed: "Results are revealed",
};
