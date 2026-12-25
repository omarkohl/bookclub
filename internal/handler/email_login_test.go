package handler_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

var (
	confirmLinkRe = regexp.MustCompile(`https://club\.example/testclub/confirm-email/([0-9a-f]{64})`)
	loginLinkRe   = regexp.MustCompile(`https://club\.example/testclub/login/([0-9a-f]{64})`)
)

func linkToken(t *testing.T, re *regexp.Regexp, m mail.Message) string {
	t.Helper()
	g := re.FindStringSubmatch(m.Text)
	if g == nil {
		t.Fatalf("no link in mail to %s: %q", m.To, m.Text)
	}
	if !strings.Contains(m.HTML, g[0]) {
		t.Errorf("HTML part lacks the link")
	}
	return g[1]
}

func me(t *testing.T, srv *httptest.Server, c *http.Client) (model.Participant, int) {
	t.Helper()
	resp, err := c.Get(srv.URL + "/api/testclub/me")
	if err != nil {
		t.Fatal(err)
	}
	var p model.Participant
	json.NewDecoder(resp.Body).Decode(&p)
	resp.Body.Close()
	return p, resp.StatusCode
}

// confirmEmail sets and confirms an email address for the client's participant.
func confirmEmail(t *testing.T, srv *httptest.Server, rec *mail.Recorder, c *http.Client, addr string) {
	t.Helper()
	resp := doJSON(t, c, http.MethodPut, srv.URL+"/api/testclub/email", fmt.Sprintf(`{"email":%q}`, addr))
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("set email: expected 202, got %d", resp.StatusCode)
	}
	token := linkToken(t, confirmLinkRe, rec.Last())
	resp = postJSON(t, newClient(t), srv.URL+"/api/testclub/confirm-email/"+token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm: expected 200, got %d", resp.StatusCode)
	}
}

func TestEmail_SetRequiresEmailEnabled(t *testing.T) {
	srv := setupTestServer(t)
	alice := createParticipant(t, srv, "Alice")
	resp := doJSON(t, loginAs(t, srv, alice.ID), http.MethodPut, srv.URL+"/api/testclub/email", `{"email":"a@example.com"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("expected 409, got %d", resp.StatusCode)
	}
}

func TestEmail_ConfirmationFlow(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := createParticipant(t, srv, "Alice")
	ac := loginAs(t, srv, alice.ID)

	resp := doJSON(t, ac, http.MethodPut, srv.URL+"/api/testclub/email", `{"email":"  Alice@Example.com "}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}
	m := rec.Last()
	if m.To != "alice@example.com" {
		t.Errorf("confirmation should go to the new address, got %q", m.To)
	}
	if p, _ := me(t, srv, ac); p.Email != "" {
		t.Errorf("email must not change before confirmation, got %q", p.Email)
	}

	token := linkToken(t, confirmLinkRe, m)
	resp = postJSON(t, newClient(t), srv.URL+"/api/testclub/confirm-email/"+token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm: expected 200, got %d", resp.StatusCode)
	}
	if p, _ := me(t, srv, ac); p.Email != "alice@example.com" {
		t.Errorf("expected confirmed email, got %q", p.Email)
	}
	resp = postJSON(t, newClient(t), srv.URL+"/api/testclub/confirm-email/"+token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("reuse: expected 404, got %d", resp.StatusCode)
	}
}

func TestEmail_UniqueAcrossParticipants(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := createParticipant(t, srv, "Alice")
	bob := createParticipant(t, srv, "Bob")
	confirmEmail(t, srv, rec, loginAs(t, srv, alice.ID), "alice@example.com")

	n := len(rec.Sent())
	resp := doJSON(t, loginAs(t, srv, bob.ID), http.MethodPut, srv.URL+"/api/testclub/email", `{"email":"ALICE@example.com"}`)
	var e struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&e)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("expected 409, got %d", resp.StatusCode)
	}
	if strings.Contains(e.Error, "Alice") {
		t.Errorf("error must not reveal the owner: %q", e.Error)
	}
	if len(rec.Sent()) != n {
		t.Error("no mail may be sent for a taken address")
	}
}

func TestEmail_PrivacyOfPublicList(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := createParticipant(t, srv, "Alice")
	confirmEmail(t, srv, rec, loginAs(t, srv, alice.ID), "alice@example.com")

	resp, _ := http.Get(srv.URL + "/api/testclub/participants")
	raw := new(strings.Builder)
	var list []model.Participant
	json.NewDecoder(teeReader(resp, raw)).Decode(&list)
	resp.Body.Close()
	if strings.Contains(raw.String(), "alice@example.com") {
		t.Errorf("public list leaks email: %s", raw.String())
	}
	for _, p := range list {
		if p.Name == "Alice" && !p.CanEmail {
			t.Error("expected can_email=true for Alice")
		}
	}
	// Admins see addresses.
	resp, _ = adminC(t, srv).Get(srv.URL + adminBase + "participants")
	raw.Reset()
	json.NewDecoder(teeReader(resp, raw)).Decode(&list)
	resp.Body.Close()
	if !strings.Contains(raw.String(), "alice@example.com") {
		t.Error("admin list should show email")
	}
}

// adminParticipant returns a participant as admins see it.
func adminParticipant(t *testing.T, srv *httptest.Server, id int) model.Participant {
	t.Helper()
	resp, err := adminC(t, srv).Get(srv.URL + adminBase + "participants")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list []model.Participant
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("participant %d not found", id)
	return model.Participant{}
}

func TestEmail_AdminSetNeedsConfirmationByDefault(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := createParticipant(t, srv, "Alice")
	old := loginAs(t, srv, alice.ID)
	url := fmt.Sprintf("%s%sparticipants/%d/email", srv.URL, adminBase, alice.ID)

	resp := doJSON(t, adminC(t, srv), http.MethodPut, url, `{"email":" Alice@example.com"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}
	if to := rec.Last().To; to != "alice@example.com" {
		t.Errorf("the link should go to the new address, got %q", to)
	}
	if p := adminParticipant(t, srv, alice.ID); p.Email != "" || p.PendingEmail != "alice@example.com" {
		t.Errorf("before confirmation: got email %q, pending %q", p.Email, p.PendingEmail)
	}
	if _, st := me(t, srv, old); st != http.StatusOK {
		t.Errorf("nothing may change before confirmation, got %d", st)
	}
	resp, _ = http.Get(srv.URL + "/api/testclub/participants")
	raw := new(strings.Builder)
	_, _ = io.Copy(raw, resp.Body)
	resp.Body.Close()
	if strings.Contains(raw.String(), "alice@example.com") {
		t.Errorf("public list leaks the pending address: %s", raw.String())
	}

	resp = postJSON(t, newClient(t), srv.URL+"/api/testclub/confirm-email/"+linkToken(t, confirmLinkRe, rec.Last()), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm: expected 200, got %d", resp.StatusCode)
	}
	if p := adminParticipant(t, srv, alice.ID); p.Email != "alice@example.com" || p.PendingEmail != "" {
		t.Errorf("after confirmation: got email %q, pending %q", p.Email, p.PendingEmail)
	}
	// Whoever was logged in by name only must log in again.
	if _, st := me(t, srv, old); st != http.StatusUnauthorized {
		t.Errorf("old session: expected 401, got %d", st)
	}
}

func TestEmail_AdminSetErrors(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	bob := createParticipant(t, srv, "Bob")
	n := len(rec.Sent())
	for _, tc := range []struct {
		name string
		id   int
		body string
		want int
	}{
		{"address of another member", bob.ID, `{"email":"alice@example.com"}`, http.StatusConflict},
		{"invalid address", bob.ID, `{"email":"nope"}`, http.StatusBadRequest},
		{"unknown participant", 9999, `{"email":"x@example.com"}`, http.StatusNotFound},
		{"address is already set", alice.ID, `{"email":"alice@example.com"}`, http.StatusOK},
	} {
		resp := doJSON(t, adminC(t, srv), http.MethodPut, fmt.Sprintf("%s%sparticipants/%d/email", srv.URL, adminBase, tc.id), tc.body)
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: expected %d, got %d", tc.name, tc.want, resp.StatusCode)
		}
	}
	if len(rec.Sent()) != n {
		t.Error("none of these may send a mail")
	}
}

func TestEmail_AdminConfirmationNeedsEmailEnabled(t *testing.T) {
	srv := setupTestServer(t)
	alice := createParticipant(t, srv, "Alice")
	resp := doJSON(t, adminC(t, srv), http.MethodPut, fmt.Sprintf("%s%sparticipants/%d/email", srv.URL, adminBase, alice.ID), `{"email":"a@example.com"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("expected 409, got %d", resp.StatusCode)
	}
}

func TestEmail_AdminSkipsConfirmationAndClears(t *testing.T) {
	srv, _ := setupMailServer(t)
	ac := adminC(t, srv)
	alice := createParticipant(t, srv, "Alice")
	url := fmt.Sprintf("%s%sparticipants/%d/email", srv.URL, adminBase, alice.ID)

	resp := doJSON(t, ac, http.MethodPut, url, `{"email":"alice@example.com","skip_confirmation":true}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	// Now Alice must log in by email; an old session ends when the admin clears it.
	st, code, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	if st != http.StatusUnauthorized || code != "email_login_required" {
		t.Errorf("expected 401 email_login_required, got %d %q", st, code)
	}
	resp = doJSON(t, ac, http.MethodPut, url, `{"email":""}`)
	resp.Body.Close()
	st, _, _ = tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	if st != http.StatusOK {
		t.Errorf("after clear: expected name-only login, got %d", st)
	}
}

func TestEmail_RemoveOwn(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := createParticipant(t, srv, "Alice")
	ac := loginAs(t, srv, alice.ID)
	confirmEmail(t, srv, rec, ac, "alice@example.com")
	resp := doJSON(t, ac, http.MethodDelete, srv.URL+"/api/testclub/email", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
	if p, _ := me(t, srv, ac); p.Email != "" {
		t.Errorf("expected no email, got %q", p.Email)
	}
}

// requestLink starts a magic link login from client c and returns the link token.
func requestLink(t *testing.T, srv *httptest.Server, rec *mail.Recorder, c *http.Client, pid int) string {
	t.Helper()
	resp := postJSON(t, c, srv.URL+"/api/testclub/login/email", fmt.Sprintf(`{"participant_id":%d}`, pid))
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("request link: expected 202, got %d", resp.StatusCode)
	}
	return linkToken(t, loginLinkRe, rec.Last())
}

type linkResult struct {
	Result string `json:"result"`
	Code   string `json:"code"`
}

func openLink(t *testing.T, srv *httptest.Server, c *http.Client, token, suffix string) (linkResult, int) {
	t.Helper()
	resp := postJSON(t, c, srv.URL+"/api/testclub/login/link/"+token+suffix, "")
	var r linkResult
	json.NewDecoder(resp.Body).Decode(&r)
	resp.Body.Close()
	return r, resp.StatusCode
}

func emailUser(t *testing.T, srv *httptest.Server, rec *mail.Recorder) model.Participant {
	t.Helper()
	alice := createParticipant(t, srv, "Alice")
	confirmEmail(t, srv, rec, loginAs(t, srv, alice.ID), "alice@example.com")
	return alice
}

func TestMagicLink_SameBrowser(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	a := newClient(t)
	token := requestLink(t, srv, rec, a, alice.ID)
	if m := rec.Last(); m.To != "alice@example.com" {
		t.Errorf("login mail to %q", m.To)
	}
	r, st := openLink(t, srv, a, token, "")
	if st != http.StatusOK || r.Result != "logged_in" {
		t.Fatalf("expected logged_in, got %d %+v", st, r)
	}
	if p, st := me(t, srv, a); st != http.StatusOK || p.ID != alice.ID {
		t.Errorf("expected Alice logged in, got %d %+v", st, p)
	}
	if _, st := openLink(t, srv, a, token, ""); st != http.StatusNotFound {
		t.Errorf("reuse: expected 404, got %d", st)
	}
}

func TestMagicLink_OtherDeviceShowsCodeForFirstBrowser(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	a, b := newClient(t), newClient(t)
	token := requestLink(t, srv, rec, a, alice.ID)

	r, _ := openLink(t, srv, b, token, "")
	if r.Result != "code" || len(r.Code) != 6 {
		t.Fatalf("expected a 6-digit code, got %+v", r)
	}
	if _, st := me(t, srv, b); st != http.StatusUnauthorized {
		t.Error("device B must not be logged in")
	}
	resp := postJSON(t, a, srv.URL+"/api/testclub/login/email/code", fmt.Sprintf(`{"code":%q}`, r.Code))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("code: expected 200, got %d", resp.StatusCode)
	}
	if _, st := me(t, srv, a); st != http.StatusOK {
		t.Error("browser A should be logged in")
	}
}

func TestMagicLink_CodeNeedsTheBindingCookie(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	a, b := newClient(t), newClient(t)
	token := requestLink(t, srv, rec, a, alice.ID)
	r, _ := openLink(t, srv, b, token, "")

	// An attacker who sees the code cannot use it without browser A's cookie.
	resp := postJSON(t, newClient(t), srv.URL+"/api/testclub/login/email/code", fmt.Sprintf(`{"code":%q}`, r.Code))
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Error("code accepted without binding cookie")
	}
}

func TestMagicLink_LogInOnThisDeviceInstead(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	a, b := newClient(t), newClient(t)
	token := requestLink(t, srv, rec, a, alice.ID)
	r, _ := openLink(t, srv, b, token, "")

	if res, st := openLink(t, srv, b, token, "/here"); st != http.StatusOK || res.Result != "logged_in" {
		t.Fatalf("here: expected logged_in, got %d %+v", st, res)
	}
	if _, st := me(t, srv, b); st != http.StatusOK {
		t.Error("device B should be logged in")
	}
	resp := postJSON(t, a, srv.URL+"/api/testclub/login/email/code", fmt.Sprintf(`{"code":%q}`, r.Code))
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Error("code must not work after the link was used on B")
	}
}

func TestMagicLink_FiveWrongCodesInvalidate(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	a, b := newClient(t), newClient(t)
	token := requestLink(t, srv, rec, a, alice.ID)
	r, _ := openLink(t, srv, b, token, "")
	wrong := "000000"
	if r.Code == wrong {
		wrong = "111111"
	}
	for i := 0; i < 5; i++ {
		resp := postJSON(t, a, srv.URL+"/api/testclub/login/email/code", fmt.Sprintf(`{"code":%q}`, wrong))
		resp.Body.Close()
	}
	resp := postJSON(t, a, srv.URL+"/api/testclub/login/email/code", fmt.Sprintf(`{"code":%q}`, r.Code))
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Error("right code must fail after 5 wrong attempts")
	}
}

func TestMagicLink_RateLimitAndNewRequestInvalidatesOld(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	a := newClient(t)
	requestLink(t, srv, rec, a, alice.ID)
	resp := postJSON(t, a, srv.URL+"/api/testclub/login/email", fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("second request within 60 s: expected 429, got %d", resp.StatusCode)
	}
}

func TestMagicLink_NoEmailNoMail(t *testing.T) {
	srv, rec := setupMailServer(t)
	bob := createParticipant(t, srv, "Bob")
	n := len(rec.Sent())
	resp := postJSON(t, newClient(t), srv.URL+"/api/testclub/login/email", fmt.Sprintf(`{"participant_id":%d}`, bob.ID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || len(rec.Sent()) != n {
		t.Errorf("expected 400 and no mail, got %d", resp.StatusCode)
	}
}

func TestMagicLink_EmailChangeInvalidatesPendingLink(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	a := newClient(t)
	token := requestLink(t, srv, rec, a, alice.ID)
	resp := doJSON(t, adminC(t, srv), http.MethodPut, fmt.Sprintf("%s%sparticipants/%d/email", srv.URL, adminBase, alice.ID), `{"email":"new@example.com","skip_confirmation":true}`)
	resp.Body.Close()
	if _, st := openLink(t, srv, a, token, ""); st != http.StatusNotFound {
		t.Errorf("expected 404 for a link to the old address, got %d", st)
	}
}

func TestEmailCountsAsLoginMethodForAdmins(t *testing.T) {
	srv, rec := setupMailServer(t)
	alice := emailUser(t, srv, rec)
	resp := doJSON(t, adminC(t, srv), http.MethodPut, fmt.Sprintf("%s%sparticipants/%d/admin", srv.URL, adminBase, alice.ID), `{"is_admin":true}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("promote with confirmed email: expected 200, got %d", resp.StatusCode)
	}
}

func TestEmail_AdminCannotLoseOnlyLoginMethod(t *testing.T) {
	srv, rec := setupMailServer(t)
	ac := adminC(t, srv)
	alice := emailUser(t, srv, rec)
	url := fmt.Sprintf("%s%sparticipants/%d/", srv.URL, adminBase, alice.ID)
	resp := doJSON(t, ac, http.MethodPut, url+"admin", `{"is_admin":true}`)
	resp.Body.Close()
	resp = doJSON(t, ac, http.MethodPut, url+"email", `{"email":""}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

// Account recovery must also stop a confirmation link that an intruder
// asked for; it would give them a login method.
func TestEmail_RecoveryEndsPendingConfirmation(t *testing.T) {
	for _, tc := range []struct{ name, method, path, body string }{
		{"clear password", http.MethodPost, "clear-password", ""},
		{"clear address", http.MethodPut, "email", `{"email":""}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, rec := setupMailServer(t)
			alice := createParticipant(t, srv, "Alice")
			resp := doJSON(t, loginAs(t, srv, alice.ID), http.MethodPut, srv.URL+"/api/testclub/email", `{"email":"intruder@example.com"}`)
			resp.Body.Close()
			token := linkToken(t, confirmLinkRe, rec.Last())

			resp = doJSON(t, adminC(t, srv), tc.method, fmt.Sprintf("%s%sparticipants/%d/%s", srv.URL, adminBase, alice.ID, tc.path), tc.body)
			resp.Body.Close()
			resp = postJSON(t, newClient(t), srv.URL+"/api/testclub/confirm-email/"+token, "")
			resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("expected 404 for the old confirmation link, got %d", resp.StatusCode)
			}
		})
	}
}

func TestResetLogin_EndsPendingConfirmation(t *testing.T) {
	_, db := setupEmptyServer(t)
	p, _ := store.NewParticipantStore(db).Create("Alice")
	conf := store.NewEmailConfirmationStore(db)
	token, err := conf.Create(p.ID, "intruder@example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ResetLogin(db, "Alice", false); err != nil {
		t.Fatal(err)
	}
	if _, err := conf.Consume(token); err == nil {
		t.Error("the pending confirmation must end")
	}
}

func TestPassword_CannotRemoveWhileEmailIsOff(t *testing.T) {
	srv := setupTestServer(t) // no mailer: an address alone cannot log in
	alice := createParticipant(t, srv, "Alice")
	c := loginAs(t, srv, alice.ID)
	setPassword(t, srv, c, `{"new_password":"alicepass"}`)
	resp := doJSON(t, adminC(t, srv), http.MethodPut, fmt.Sprintf("%s%sparticipants/%d/email", srv.URL, adminBase, alice.ID), `{"email":"alice@example.com","skip_confirmation":true}`)
	resp.Body.Close()
	_, _, c = tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"alicepass"}`, alice.ID))
	resp = doJSON(t, c, http.MethodDelete, srv.URL+"/api/testclub/password", `{"current_password":"alicepass"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func teeReader(resp *http.Response, b *strings.Builder) io.Reader {
	return io.TeeReader(resp.Body, b)
}
