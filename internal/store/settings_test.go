package store_test

import (
	"testing"
	"time"

	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

func TestSettingsStore_DefaultValues(t *testing.T) {
	db := newTestDB(t)
	ss := store.NewSettingsStore(db)

	s, err := ss.Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if s.CreditBudget != 100 {
		t.Errorf("expected credit_budget=100, got %d", s.CreditBudget)
	}
	if s.Phase != "nominating" || s.PhaseChangeID == 0 {
		t.Errorf("expected phase nominating with a phase change id, got %q %d", s.Phase, s.PhaseChangeID)
	}
	if s.RequireLoginMethod {
		t.Error("expected require_login_method=false")
	}
}

func TestSettingsStore_Update(t *testing.T) {
	db := newTestDB(t)
	ss := store.NewSettingsStore(db)

	err := ss.Update(&model.Settings{
		CreditBudget:       200,
		RequireLoginMethod: true,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	s, err := ss.Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if s.CreditBudget != 200 {
		t.Errorf("expected 200, got %d", s.CreditBudget)
	}
	if !s.RequireLoginMethod {
		t.Error("expected require_login_method=true")
	}
}

func TestSettingsStore_SetPhase(t *testing.T) {
	db := newTestDB(t)
	ss := store.NewSettingsStore(db)
	before, _ := ss.Get()

	changed, err := ss.SetPhase("voting", time.Now())
	if err != nil || !changed {
		t.Fatalf("SetPhase: changed=%v err=%v", changed, err)
	}
	s, _ := ss.Get()
	if s.Phase != "voting" || s.PhaseChangeID <= before.PhaseChangeID {
		t.Errorf("expected voting with new id, got %q %d", s.Phase, s.PhaseChangeID)
	}
	if changed, _ := ss.SetPhase("voting", time.Now()); changed {
		t.Error("same phase must not count as a change")
	}
	if _, err := ss.SetPhase("open", time.Now()); err == nil {
		t.Error("expected error for invalid phase")
	}
}
