package scheduler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/omar/bookclub/internal/i18n"
	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

// unsubscribeSecret names the key in app_secrets that signs unsubscribe links.
const unsubscribeSecret = "unsubscribe"

// UnsubscribeSecret returns the key that signs unsubscribe links.
func UnsubscribeSecret(notes *store.NotificationStore) ([]byte, error) {
	return notes.Secret(unsubscribeSecret)
}

func unsubscribeMAC(secret []byte, participantID int, kind string) string {
	m := hmac.New(sha256.New, secret)
	_, _ = fmt.Fprintf(m, "%d.%s", participantID, kind) // a hash never fails
	return hex.EncodeToString(m.Sum(nil))
}

// UnsubscribeToken is a signed token that turns off one kind of email for
// one participant without a login.
func UnsubscribeToken(secret []byte, participantID int, kind string) string {
	return fmt.Sprintf("%d.%s.%s", participantID, kind, unsubscribeMAC(secret, participantID, kind))
}

// ParseUnsubscribeToken checks a token and returns what it is for.
func ParseUnsubscribeToken(secret []byte, token string) (participantID int, kind string, ok bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, "", false
	}
	id, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, "", false
	}
	if _, known := model.NotificationDefault(parts[1]); !known {
		return 0, "", false
	}
	if !hmac.Equal([]byte(parts[2]), []byte(unsubscribeMAC(secret, id, parts[1]))) {
		return 0, "", false
	}
	return id, parts[1], true
}

// formatDeadline shows a deadline in the club time zone: 2030-01-05 18:00 (UTC).
func formatDeadline(d *time.Time, tz string) string {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc, tz = time.UTC, "UTC"
	}
	return d.In(loc).Format("2006-01-02 15:04") + " (" + tz + ")"
}

// compose builds one reminder email in the recipient's language. Results
// are never in emails.
func (s *Scheduler) compose(kind string, r store.Recipient, st *model.Settings, token string) mail.Message {
	lang := r.Language
	clubURL := s.cfg.BaseURL + "/" + s.cfg.Club + "/"
	subject := i18n.T(lang, kind)
	var lines []string
	switch kind {
	case model.NotifyNominatingStarted:
		lines = []string{i18n.T(lang, "nominating_started_body")}
		if st.NominatingDeadline != nil {
			lines = append(lines, i18n.T(lang, "nominations_close_on", formatDeadline(st.NominatingDeadline, st.Timezone)))
		}
	case model.NotifyNominatingReminder:
		lines = []string{
			i18n.T(lang, "nominating_reminder_body"),
			i18n.T(lang, "nominations_close_on", formatDeadline(st.NominatingDeadline, st.Timezone)),
		}
	case model.NotifyVotingStarted:
		lines = []string{
			i18n.T(lang, "voting_started_body"),
			i18n.T(lang, "credits_used", r.CreditsUsed, st.CreditBudget),
		}
		if st.VotingDeadline != nil {
			lines = append(lines, i18n.T(lang, "voting_ends_on", formatDeadline(st.VotingDeadline, st.Timezone)))
		}
	case model.NotifyVotingReminder:
		lines = []string{
			i18n.T(lang, "credits_left", st.CreditBudget-r.CreditsUsed, st.CreditBudget),
			i18n.T(lang, "voting_ends_on", formatDeadline(st.VotingDeadline, st.Timezone)),
		}
	case model.NotifyRevealed:
		lines = []string{i18n.T(lang, "revealed_body")}
	}
	unsubURL := s.cfg.BaseURL + "/" + s.cfg.Club + "/unsubscribe/" + token
	apiUnsubURL := s.cfg.BaseURL + "/api/" + s.cfg.Club + "/unsubscribe/" + token

	text := fmt.Sprintf("%s\n\n%s\n\n%s\n\n-- \n%s\n",
		i18n.T(lang, "hello", r.Name), strings.Join(lines, "\n"), clubURL, i18n.T(lang, "stop_text", unsubURL))
	var b strings.Builder
	fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(i18n.T(lang, "hello", r.Name)))
	for _, l := range lines {
		fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(l))
	}
	fmt.Fprintf(&b, `<p><a href="%[1]s">%[1]s</a></p>`, html.EscapeString(clubURL))
	fmt.Fprintf(&b, `<p style="color:#78716c;font-size:12px"><a href="%s">%s</a></p>`,
		html.EscapeString(unsubURL), html.EscapeString(i18n.T(lang, "stop_link")))
	return mail.Message{
		To:      r.Email,
		Subject: "Book Club: " + subject,
		Text:    text,
		HTML:    b.String(),
		Headers: map[string]string{
			// One-click unsubscribe (RFC 8058): mail clients POST to this URL.
			"List-Unsubscribe":      "<" + apiUnsubURL + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}
}
