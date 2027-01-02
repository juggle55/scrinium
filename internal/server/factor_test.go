package server

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
)

// codeNow is what an app shows after some steps of 30 seconds. A second implementation, on purpose.
func codeNow(t *testing.T, key string, after int64) string {
	t.Helper()
	raw, err := base32.StdEncoding.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	var step [8]byte
	binary.BigEndian.PutUint64(step[:], uint64(time.Now().Unix()/30+after))
	mac := hmac.New(sha1.New, raw)
	mac.Write(step[:])
	sum := mac.Sum(nil)
	at := sum[19] & 15
	n := (int(sum[at])&127)<<24 | int(sum[at+1])<<16 | int(sum[at+2])<<8 | int(sum[at+3])
	return fmt.Sprintf("%06d", n%1000000)
}

const factorPath = "/api/v1/auth/second-factor"

// turnOn goes through all steps, and returns the key and the recovery codes.
func (s *accountServer) turnOn(who *http.Cookie) (key string, codes []string) {
	s.t.Helper()
	s.confirm(who)
	n := decode[auth.NewFactor](s.t, s.call(who, "POST", factorPath+"/options", "", 200))
	// A code of a moment ago, so that the one of now was not used yet.
	return n.Key, decode[recoveryCodes](s.t, s.call(who, "POST", factorPath, inBody(factorProof{n.Setup, codeNow(s.t, n.Key, -1)}), 200)).Codes
}

func TestSecondFactorAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	get := func() secondFactor { return decode[secondFactor](t, s.call(s.alice, "GET", factorPath, "", 200)) }
	if f := get(); f.On || f.Problem != nil {
		t.Errorf("before: %+v", f)
	}
	hasCode(t, s.call(s.alice, "POST", factorPath+"/options", "", 403), "confirmFirst")
	hasCode(t, s.call(s.alice, "POST", factorPath, `{"setup":"x","code":"123456"}`, 404), "factorSetupOver")
	key, codes := s.turnOn(s.alice)
	if f := get(); !f.On || f.CodesLeft != 10 || len(codes) != 10 {
		t.Errorf("after: %+v, %v", f, codes)
	}

	// The password alone gives no session.
	ticket := func() string {
		t.Helper()
		rec := s.call(nil, "POST", "/api/v1/auth/login", goodLogin, 200)
		out := decode[loginAnswer](t, rec)
		if out.User != nil || out.Ticket == "" || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("after the password: %s, %v", rec.Body, rec.Result().Cookies())
		}
		return out.Ticket
	}
	with := func(ticket, code string) string { return inBody(loginWithCode{ticket, code}) }
	first := ticket()
	hasCode(t, s.call(nil, "POST", "/api/v1/auth/login/code", with(first, "12345"), 401), "wrongCode")
	hasCode(t, s.call(nil, "POST", "/api/v1/auth/login/code", with("x", "123456"), 404), "loginOver")
	rec := s.call(nil, "POST", "/api/v1/auth/login/code", with(first, codeNow(t, key, 0)), 200)
	if out := decode[codeLogin](t, rec); out.User.Name != "alice" || out.CodesLeft != nil {
		t.Errorf("%+v", out)
	}
	cookie := rec.Result().Cookies()[0]
	s.call(cookie, "GET", "/api/v1/auth/me", "", 200)
	s.call(cookie, "POST", "/api/v1/auth/passkeys/options", "", 200) // confirmed by both
	rec = s.call(nil, "POST", "/api/v1/auth/login/code", with(ticket(), codes[0]), 200)
	if out := decode[codeLogin](t, rec); out.CodesLeft == nil || *out.CodesLeft != 9 {
		t.Errorf("a recovery code: %+v", out)
	}

	// Five minutes later, the password alone does not confirm anything either.
	if _, err := s.db.Exec(`UPDATE sessions SET confirmed_at = NULL`); err != nil {
		t.Fatal(err)
	}
	hasCode(t, s.call(s.alice, "DELETE", factorPath, "", 403), "confirmFirst")
	hasCode(t, s.call(s.alice, "POST", factorPath+"/codes", "", 403), "confirmFirst")
	hasCode(t, s.call(s.alice, "POST", "/api/v1/auth/confirm", `{"password":"correct horse battery"}`, 400), "codeNeeded")
	hasCode(t, s.call(s.alice, "POST", "/api/v1/auth/confirm", `{"password":"correct horse battery","code":"1"}`, 400), "wrongCode") // not 401, the login is fine
	s.call(s.alice, "POST", "/api/v1/auth/confirm", inBody(confirmation{Password: "correct horse battery", Code: codes[1]}), 204)
	if again := decode[recoveryCodes](t, s.call(s.alice, "POST", factorPath+"/codes", "", 200)).Codes; len(again) != 10 || again[0] == codes[0] {
		t.Errorf("new recovery codes: %v", again)
	}
	s.call(s.alice, "DELETE", factorPath, "", 204)
	s.call(s.alice, "DELETE", factorPath, "", 204) // another window was faster
	hasCode(t, s.call(s.alice, "POST", factorPath+"/codes", "", 404), "noSecondFactor")
	s.call(s.login("alice"), "GET", "/api/v1/auth/me", "", 200)
}

func TestAdministratorsRemoveSecondFactors(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.turnOn(s.bob)
	path := fmt.Sprint("/api/v1/admin/users/", decode[auth.User](t, s.call(s.bob, "GET", "/api/v1/auth/me", "", 200)).ID, "/password")
	has := func() bool {
		return strings.Contains(s.call(s.alice, "GET", "/api/v1/admin/users", "", 200).Body.String(), `"secondFactor":true`)
	}
	if !has() {
		t.Error("the list does not show it")
	}
	s.confirm(s.alice)
	s.call(s.alice, "POST", path, `{"password":"another password"}`, 200)
	if !has() {
		t.Error("a new password has removed it")
	}
	s.call(s.alice, "POST", path, `{"password":"correct horse battery","removeSecondFactor":true}`, 200)
	if has() {
		t.Error("it is still there")
	}
	s.call(s.login("bob"), "GET", "/api/v1/auth/me", "", 200)
}

func TestNoSecondFactorWithoutSecretKey(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, nil)
	if f := decode[secondFactor](t, s.call(s.alice, "GET", factorPath, "", 200)); len(f.Problem) == 0 || f.Problem[0].Code != "noKey" {
		t.Errorf("%+v", f)
	}
	s.confirm(s.alice)
	hasCode(t, s.call(s.alice, "POST", factorPath+"/options", "", 409), "noKey")
}
