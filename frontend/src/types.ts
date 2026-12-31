export interface Participant {
  id: number;
  name: string;
  has_password?: boolean;
  is_admin?: boolean;
  /** Shown only to the participant and to admins. */
  email?: string;
  /** An address that waits for confirmation. Shown only to admins. */
  pending_email?: string;
  can_email?: boolean;
  language?: string;
  created_at?: string;
}

export interface Book {
  id: number;
  title: string;
  authors: string;
  description?: string;
  link?: string;
  nominated_by: number | null;
  status: string;
  created_at?: string;
}

export interface Rating {
  /** Empty for the own rating. */
  name?: string;
  stars: number;
  review: string;
}

/** A book the club has read, as the logged-in member sees it. */
export interface ArchivedBook extends Book {
  my_rating: Rating | null;
  /** Ratings of others; empty until the member rates the book. */
  ratings: Rating[];
  /** The votes when the book was archived. */
  votes: VoteDetail[];
  score: number;
}

export type Phase = "nominating" | "voting" | "revealed";

export interface Settings {
  credit_budget: number;
  phase: Phase;
  /** Changes with every phase change. */
  phase_change_id: number;
  /** Club time zone (IANA name). */
  timezone: string;
  /** In club time with offset, e.g. 2030-01-10T18:00:00+01:00; null = none. */
  nominating_deadline: string | null;
  voting_deadline: string | null;
  require_login_method: boolean;
  email_enabled: boolean;
}

export interface Vote {
  participant_id: number;
  book_id: number;
  credits: number;
}

export interface VoteDetail {
  participant_name: string;
  credits: number;
}

export interface BookScore {
  book_id: number;
  score: number;
  votes: VoteDetail[];
}

export interface ParticipantStat {
  id: number;
  name: string;
  credits_used: number;
  has_nomination: boolean;
}
