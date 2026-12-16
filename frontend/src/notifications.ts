import type { TFunction } from "i18next";

const KINDS = [
  "nominating_started",
  "nominating_reminder",
  "voting_started",
  "voting_reminder",
  "revealed",
] as const;

/** What a kind of reminder email is about, for people. */
export function notificationLabel(t: TFunction, kind: string): string {
  const known = KINDS.find((k) => k === kind);
  return known ? t(`notifications.${known}`) : kind;
}
