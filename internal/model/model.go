package model

import "time"

type Settings struct {
	CreditBudget int `json:"credit_budget"`
	// Phase is nominating, voting or revealed. Change it with SetPhase only.
	Phase string `json:"phase"`
	// PhaseChangeID identifies the current phase change (read only).
	PhaseChangeID      int  `json:"phase_change_id"`
	RequireLoginMethod bool `json:"require_login_method"`
	// Timezone is the club time zone (IANA name) for deadlines.
	Timezone string `json:"timezone"`
	// Deadlines end their phase automatically. nil = none. Change them
	// with SetSchedule only.
	NominatingDeadline *time.Time `json:"nominating_deadline"`
	VotingDeadline     *time.Time `json:"voting_deadline"`
	// EmailEnabled is not stored: it is true when SMTP is configured.
	EmailEnabled bool `json:"email_enabled"`
}

// Phases of a round. Nominating: nominate and vote. Voting: vote only,
// nominations are frozen. Revealed: results are visible, no changes.
const (
	PhaseNominating = "nominating"
	PhaseVoting     = "voting"
	PhaseRevealed   = "revealed"
)

// ValidPhase reports whether p is a known phase.
func ValidPhase(p string) bool {
	return p == PhaseNominating || p == PhaseVoting || p == PhaseRevealed
}

type Participant struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	HasPassword bool   `json:"has_password"`
	IsAdmin     bool   `json:"is_admin"`
	// Email is the confirmed address. Only its owner and admins may see it.
	Email string `json:"email,omitempty"`
	// PendingEmail is an address that waits for confirmation. Only admins see it.
	PendingEmail string `json:"pending_email,omitempty"`
	// CanEmail is not stored: it is true when the participant has an address
	// and email is configured, so that the login form can offer a link.
	CanEmail bool `json:"can_email"`
	// Language is the language of the participant's emails: en or de.
	// Only its owner and admins see it.
	Language  string    `json:"language,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Book struct {
	ID          int       `json:"id"`
	Title       string    `json:"title"`
	Authors     string    `json:"authors"`
	Description string    `json:"description,omitempty"`
	Link        string    `json:"link,omitempty"`
	NominatedBy *int      `json:"nominated_by"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

// ArchivedBook is a book the club has read, as one member sees it.
type ArchivedBook struct {
	Book
	// MyRating is the member's own rating; nil if there is none.
	MyRating *Rating `json:"my_rating"`
	// Ratings are those of the other members. Empty until the member rates.
	Ratings []Rating `json:"ratings"`
	// Votes and Score are how the book stood in the vote when it was
	// archived; everyone sees them.
	Votes []VoteDetail `json:"votes"`
	Score float64      `json:"score"`
}

// Rating is a member's opinion of an archived book.
type Rating struct {
	// Name of the member; empty for the own rating.
	Name   string `json:"name,omitempty"`
	Stars  int    `json:"stars"`
	Review string `json:"review"`
}

type Vote struct {
	ParticipantID int `json:"participant_id"`
	BookID        int `json:"book_id"`
	Credits       int `json:"credits"`
}

// VoteDetail holds a participant's credit allocation for a book.
type VoteDetail struct {
	ParticipantName string `json:"participant_name"`
	Credits         int    `json:"credits"`
}

// BookScore holds a book's aggregated QV score and per-participant vote details.
type BookScore struct {
	BookID int          `json:"book_id"`
	Score  float64      `json:"score"`
	Votes  []VoteDetail `json:"votes"`
}

// ParticipantStat holds a participant's activity summary for the admin view.
type ParticipantStat struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	CreditsUsed   int    `json:"credits_used"`
	HasNomination bool   `json:"has_nomination"`
}

// Kinds of reminder emails.
const (
	NotifyNominatingStarted  = "nominating_started"
	NotifyNominatingReminder = "nominating_reminder"
	NotifyVotingStarted      = "voting_started"
	NotifyVotingReminder     = "voting_reminder"
	NotifyRevealed           = "revealed"
)

// NotificationKinds lists the reminder emails and whether each is on by
// default. Members can turn each one on or off.
var NotificationKinds = []NotificationPref{
	{Kind: NotifyNominatingStarted, Enabled: true},
	{Kind: NotifyNominatingReminder, Enabled: false},
	{Kind: NotifyVotingStarted, Enabled: true},
	{Kind: NotifyVotingReminder, Enabled: true},
	{Kind: NotifyRevealed, Enabled: true},
}

// NotificationPref says whether a participant gets one kind of email.
type NotificationPref struct {
	Kind    string `json:"kind"`
	Enabled bool   `json:"enabled"`
}

// NotificationDefault returns the default of a kind and whether the kind exists.
func NotificationDefault(kind string) (enabled, ok bool) {
	for _, k := range NotificationKinds {
		if k.Kind == kind {
			return k.Enabled, true
		}
	}
	return false, false
}
