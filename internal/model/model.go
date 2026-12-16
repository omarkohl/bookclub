package model

import "time"

type Settings struct {
	CreditBudget       int    `json:"credit_budget"`
	VotingState        string `json:"voting_state"`
	RequireLoginMethod bool   `json:"require_login_method"`
	// EmailEnabled is not stored: it is true when SMTP is configured.
	EmailEnabled bool `json:"email_enabled"`
}

type Participant struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	HasPassword bool   `json:"has_password"`
	IsAdmin     bool   `json:"is_admin"`
	// Email is the confirmed address. Only its owner and admins may see it.
	Email string `json:"email,omitempty"`
	// CanEmail is not stored: it is true when the participant has an address
	// and email is configured, so that the login form can offer a link.
	CanEmail  bool      `json:"can_email"`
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
