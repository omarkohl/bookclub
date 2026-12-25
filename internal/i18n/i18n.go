// Package i18n holds the texts of emails in every supported language.
package i18n

import "fmt"

// Languages are the supported languages. The first one is the default.
var Languages = []string{"en", "de"}

// Valid reports whether lang is a supported language.
func Valid(lang string) bool {
	for _, l := range Languages {
		if l == lang {
			return true
		}
	}
	return false
}

// T returns the text for key in lang, formatted with args. It falls back to
// English for an unknown language.
func T(lang, key string, args ...any) string {
	msgs, ok := messages[lang]
	if !ok {
		msgs = messages["en"]
	}
	msg, ok := msgs[key]
	if !ok {
		msg = messages["en"][key]
	}
	if len(args) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}

var messages = map[string]map[string]string{
	"en": {
		"hello":                    "Hello %s,",
		"stop_text":                "To stop these emails: %s",
		"stop_link":                "Stop these emails",
		"credits_used":             "You have used %d of %d credits.",
		"credits_left":             "You have %d of %d credits left.",
		"nominations_close_on":     "Nominations close on %s.",
		"voting_ends_on":           "Voting ends on %s.",
		"nominating_started":       "Nominations are open",
		"nominating_started_body":  "A new round has started. Nominate a book you want to read. You can also vote already.",
		"nominating_reminder":      "Nominations close soon",
		"nominating_reminder_body": "You have not nominated a book yet.",
		"voting_started":           "Voting has started",
		"voting_started_body":      "Nominations are closed. Distribute your credits.",
		"voting_reminder":          "Voting ends soon",
		"revealed":                 "Results are revealed",
		"revealed_body":            "Voting is closed. See which book the club picked.",
		"confirm_subject":          "Confirm your email address",
		"confirm_intro":            "Open this link to use this address for the Book Club:",
		"confirm_outro":            "The link is valid for 24 hours. If you did not ask for this, ignore this email.",
		"confirm_admin_subject":    "Confirm your email address",
		"confirm_admin_intro":      "An admin of your Book Club added this address for you. Open this link to confirm it:",
		"confirm_admin_outro":      "The link is valid for 24 hours. If you are not a member of a Book Club, ignore this email.",
		"login_subject":            "Your Book Club login link",
		"login_intro":              "Open this link to log in to the Book Club:",
		"login_outro":              "The link is valid for 15 minutes and works once. If you did not ask for this, ignore this email.",
	},
	"de": {
		"hello":                    "Hallo %s,",
		"stop_text":                "Diese E-Mails abbestellen: %s",
		"stop_link":                "Diese E-Mails abbestellen",
		"credits_used":             "Du hast %d von %d Credits verteilt.",
		"credits_left":             "Du hast noch %d von %d Credits übrig.",
		"nominations_close_on":     "Nominierungen schließen am %s.",
		"voting_ends_on":           "Die Abstimmung endet am %s.",
		"nominating_started":       "Nominierungen sind offen",
		"nominating_started_body":  "Eine neue Runde hat begonnen. Nominiere ein Buch, das du lesen möchtest. Du kannst auch schon abstimmen.",
		"nominating_reminder":      "Nominierungen schließen bald",
		"nominating_reminder_body": "Du hast noch kein Buch nominiert.",
		"voting_started":           "Die Abstimmung hat begonnen",
		"voting_started_body":      "Die Nominierungen sind geschlossen. Verteile deine Credits.",
		"voting_reminder":          "Die Abstimmung endet bald",
		"revealed":                 "Die Ergebnisse sind da",
		"revealed_body":            "Die Abstimmung ist beendet. Sieh nach, welches Buch der Club gewählt hat.",
		"confirm_subject":          "Bestätige deine E-Mail-Adresse",
		"confirm_intro":            "Öffne diesen Link, um diese Adresse für den Book Club zu verwenden:",
		"confirm_outro":            "Der Link ist 24 Stunden gültig. Wenn du das nicht angefordert hast, ignoriere diese E-Mail.",
		"confirm_admin_subject":    "Bestätige deine E-Mail-Adresse",
		"confirm_admin_intro":      "Ein Admin deines Book Clubs hat diese Adresse für dich eingetragen. Öffne diesen Link, um sie zu bestätigen:",
		"confirm_admin_outro":      "Der Link ist 24 Stunden gültig. Wenn du in keinem Book Club bist, ignoriere diese E-Mail.",
		"login_subject":            "Dein Login-Link für den Book Club",
		"login_intro":              "Öffne diesen Link, um dich beim Book Club anzumelden:",
		"login_outro":              "Der Link ist 15 Minuten gültig und funktioniert einmal. Wenn du das nicht angefordert hast, ignoriere diese E-Mail.",
	},
}
