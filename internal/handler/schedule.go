package handler

import (
	"net/http"
	"time"

	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

// deadlineLayout is how the admin enters a deadline: wall time in the club
// time zone, as an HTML datetime-local input gives it.
const deadlineLayout = "2006-01-02T15:04"

// inClubTime shows the deadlines in the club time zone (s.Timezone must be set).
func inClubTime(s *model.Settings) {
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		loc = time.UTC
	}
	for _, d := range []*time.Time{s.NominatingDeadline, s.VotingDeadline} {
		if d != nil {
			*d = d.In(loc)
		}
	}
}

// parseDeadline parses a deadline in loc; "" means none.
func parseDeadline(v string, loc *time.Location) (*time.Time, bool) {
	if v == "" {
		return nil, true
	}
	t, err := time.ParseInLocation(deadlineLayout, v, loc)
	if err != nil {
		return nil, false
	}
	return &t, true
}

func registerScheduleRoutes(adminMux *http.ServeMux, adminPrefix string, ss *store.SettingsStore,
	present func(*model.Settings) *model.Settings, now func() time.Time) {
	respond := func(w http.ResponseWriter) {
		s, err := ss.Get()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get settings")
			return
		}
		writeJSON(w, http.StatusOK, present(s))
	}

	// Change the phase (any direction). Entering a phase whose deadline
	// has passed is refused: it would end at once.
	adminMux.HandleFunc("PUT "+adminPrefix+"phase", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Phase string `json:"phase"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if !model.ValidPhase(req.Phase) {
			writeError(w, http.StatusBadRequest, "phase must be nominating, voting or revealed")
			return
		}
		s, err := ss.Get()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get settings")
			return
		}
		deadline := map[string]*time.Time{
			model.PhaseNominating: s.NominatingDeadline,
			model.PhaseVoting:     s.VotingDeadline,
		}[req.Phase]
		if s.Phase != req.Phase && deadline != nil && !now().Before(*deadline) {
			writeError(w, http.StatusBadRequest, "the deadline of this phase has passed; move or clear it first")
			return
		}
		if _, err := ss.SetPhase(req.Phase, now()); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to set phase")
			return
		}
		respond(w)
	})

	// Set the club time zone and the deadlines (wall time in that zone;
	// "" clears a deadline).
	adminMux.HandleFunc("PUT "+adminPrefix+"schedule", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Timezone           string `json:"timezone"`
			NominatingDeadline string `json:"nominating_deadline"`
			VotingDeadline     string `json:"voting_deadline"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		tz := req.Timezone
		if tz == "" {
			tz = present(&model.Settings{}).Timezone
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			writeError(w, http.StatusBadRequest, "unknown time zone")
			return
		}
		nom, ok1 := parseDeadline(req.NominatingDeadline, loc)
		vote, ok2 := parseDeadline(req.VotingDeadline, loc)
		if !ok1 || !ok2 {
			writeError(w, http.StatusBadRequest, "deadlines must look like 2030-01-31T18:00")
			return
		}
		t := now()
		if (nom != nil && !nom.After(t)) || (vote != nil && !vote.After(t)) {
			writeError(w, http.StatusBadRequest, "a deadline must be in the future")
			return
		}
		if nom != nil && vote != nil && !vote.After(*nom) {
			writeError(w, http.StatusBadRequest, "the voting deadline must be after the nominating deadline")
			return
		}
		if err := ss.SetSchedule(req.Timezone, nom, vote); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save schedule")
			return
		}
		respond(w)
	})
}
