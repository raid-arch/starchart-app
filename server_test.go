package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testIPs = []string{"127.0.0.1", "192.168.0.12"}

func testWork(title string) *Work {
	return &Work{Name: title, Graph: json.RawMessage(`{"nodes":[],"links":[]}`)}
}
func setup(t *testing.T, dir string) *server {
	t.Helper()
	s, err := newServer(dir, testIPs)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func TestHandoff(t *testing.T) {
	dir := t.TempDir()
	s := setup(t, dir)
	now := time.Now()
	call := func(q Request) result { return s.handle(q, q.Client == "desktop-session1", now) }
	id := call(Request{Action: "create", Work: testWork("one")})["id"].(string)
	pc := Request{ID: id, Action: "open", Client: "desktop-session1"}
	phone := Request{ID: id, Action: "open", Client: "mobile-session-1"}
	pc.Lease = call(pc)["lease"].(string)
	pc.Revision = 1
	if call(phone)["lease"] != nil {
		t.Fatal("second editor")
	}
	phone.Action = "take"
	if call(phone)["waiting"] != true {
		t.Fatal("no handoff requested")
	}
	pc.Action = "sync"
	if call(pc)["handoff"] != true {
		t.Fatal("holder was not notified")
	}
	pc.Action = "release"
	pc.Work = testWork("final text")
	if call(pc)["revision"] != 2 {
		t.Fatal("last write rejected")
	}
	if call(Request{ID: id, Action: "open", Client: "unrelated-client"})["lease"] != nil {
		t.Fatal("reserved handoff stolen")
	}
	next := call(phone)
	if next["revision"] != 2 || !strings.Contains(string(next["work"].(json.RawMessage)), "final text") {
		t.Fatal("missing final write")
	}
	pc.Action = "sync"
	pc.Revision = 2
	if call(pc)["lost"] != true {
		t.Fatal("late write accepted")
	}
	phone.Action = "sync"
	phone.Lease = next["lease"].(string)
	phone.Revision = 1
	if call(phone)["lost"] != true {
		t.Fatal("stale revision accepted")
	}
	phone.Revision = 2
	phone.Work = testWork("new text")
	if call(phone)["revision"] != 3 {
		t.Fatal("new editor can't save")
	}
	now = now.Add(ttl + time.Second)
	if call(phone)["lost"] != true {
		t.Fatal("expired token accepted")
	}
	phone.Action = "resume"
	if call(phone)["lease"] != nil {
		t.Fatal("resumed with stale version")
	}
	phone.Revision = 3
	if call(phone)["lease"] == nil {
		t.Fatal("failed to resume unchanged version")
	}
	s = setup(t, dir)
	pc.Action = "open"
	if res := call(pc); res["lease"] == nil || res["revision"] != 3 || s.projects[id].Name != "new text" {
		t.Fatal("restart lost data or kept lock")
	}
}
func TestIndependentProjectsAndSnapshots(t *testing.T) {
	s := setup(t, t.TempDir())
	now := time.Now()
	for _, client := range []string{"desktop-session1", "mobile-session-1"} {
		id := s.handle(Request{Action: "create", Work: testWork("one")}, false, now)["id"].(string)
		q := Request{Action: "open", ID: id, Client: client}
		q.Lease = s.handle(q, false, now)["lease"].(string)
		q.Action = "sync"
		q.Work = testWork("two")
		for i := 1; i < 40; i++ {
			q.Revision = i
			now = now.Add(7 * time.Second)
			if s.handle(q, false, now)["revision"] != i+1 {
				t.Fatal("write failed")
			}
		}
		files, err := os.ReadDir(filepath.Join(s.dir, id))
		if err != nil || len(files) != 3 {
			t.Fatal("expected backup and two latest versions", len(files), err)
		}
	}
}
func TestPrivatePairing(t *testing.T) {
	s := setup(t, t.TempDir())
	api := func(peer, host, origin, key, action, code string) int {
		body, _ := json.Marshal(Request{Action: action, Code: code})
		r := httptest.NewRequest("POST", "http://"+host+":"+port+"/api", strings.NewReader(string(body)))
		r.RemoteAddr = peer + ":54321"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://"+origin+":"+port)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	pc, host, phone := "127.0.0.1", "192.168.0.12", "192.168.0.20"
	if api(pc, pc, pc, s.key, "pair", "") != 200 || s.code == "" {
		t.Fatal("no pair code")
	}
	code := s.code
	if api(phone, host, host, "", "join", code) != 200 || api(phone, host, host, "", "join", code) != 401 {
		t.Fatal("pair must be single use")
	}
	if api(phone, host, host, s.key, "list", "") != 200 {
		t.Fatal("paired phone rejected")
	}
	if api(phone, host, host, "", "list", "") != 401 || api(phone, host, "example.com", s.key, "list", "") != 403 ||
		api(phone, "example.com", "example.com", s.key, "list", "") != 403 || api("203.0.113.2", host, host, s.key, "list", "") != 403 {
		t.Fatal("request guard bypassed")
	}
	if api(pc, pc, pc, s.key, "pair", "") != 200 {
		t.Fatal("pair failed")
	}
	blocked := s.code
	for i := 0; i < 5; i++ {
		api(phone, host, host, "", "join", "invalid")
	}
	if api(phone, host, host, "", "join", blocked) != 401 {
		t.Fatal("too many attempts accepted")
	}
	api(pc, pc, pc, s.key, "pair", "")
	s.codeUntil = time.Now().Add(-time.Minute)
	if api(phone, host, host, "", "join", s.code) != 401 {
		t.Fatal("expired code accepted")
	}
}
