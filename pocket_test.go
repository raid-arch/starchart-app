package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPocketCheckoutRestartAndReturn(t *testing.T) {
	dir := t.TempDir()
	s := setup(t, dir)
	now := time.Now()
	id := s.handle(Request{Action: "create", Work: testWork("出発前")}, true, now)["id"].(string)
	call := func(action string) result {
		return s.handle(Request{ID: id, Action: action, Client: "desktop-session1"}, true, now)
	}
	phone := travelRequest{Device: random(), Action: "fetch"}
	send := func() result { return s.travelAction(s.projects[id], phone, now) }
	if call("offer")["codes"] == nil {
		t.Fatal("QR not generated")
	}
	phone.Revision = send()["revision"].(int)
	if s.projects[id].travel.Active {
		t.Fatal("reading must not transfer ownership")
	}
	phone.Action = "confirm"
	if send()["active"] != true {
		t.Fatal("checkout not confirmed")
	}
	if send()["active"] != true {
		t.Fatal("lost acknowledgement must be recoverable")
	}
	if s.travelAction(s.projects[id], travelRequest{Device: random(), Action: "fetch"}, now)["error"] == nil {
		t.Fatal("second device accepted")
	}
	now = now.Add(36 * time.Hour)
	s = setup(t, dir)
	if call("open")["away"] != true || call("read")["work"] == nil {
		t.Fatal("missing offline lock or read access")
	}
	for _, action := range []string{"open", "resume", "take", "sync", "release"} {
		if call(action)["lease"] != nil {
			t.Fatal("offline writer displaced", action)
		}
	}
	phone.Action = "status"
	if send()["requested"] != true {
		t.Fatal("return request missing")
	}
	phone.Action = "save"
	phone.Sequence = 4
	phone.Work = testWork("スマホの変更")
	if send()["saved"] != 4 {
		t.Fatal("phone save rejected")
	}
	s = setup(t, dir)
	phone.Sequence = 2
	phone.Work = testWork("古い版")
	if send()["saved"] != 4 || s.projects[id].Revision != 2 {
		t.Fatal("stale write not ignored")
	}
	phone.Action = "return"
	if send()["error"] == nil || !s.projects[id].travel.Active {
		t.Fatal("returned without latest save")
	}
	phone.Sequence = 4
	if send()["returned"] != true {
		t.Fatal("return failed")
	}
	s = setup(t, dir)
	if send()["returned"] != true || call("open")["lease"] == nil || s.projects[id].Name != "スマホの変更" {
		t.Fatal("return not durable")
	}
	phone.Action = "save"
	phone.Sequence = 5
	if send()["returned"] != true || s.projects[id].Name != "スマホの変更" {
		t.Fatal("late phone write accepted")
	}
}

func TestPocketOfferCannotReplaceActiveWriter(t *testing.T) {
	s := setup(t, t.TempDir())
	now := time.Now()
	id := s.handle(Request{Action: "create", Work: testWork("one")}, true, now)["id"].(string)
	p := s.projects[id]
	if s.offer(p, now)["error"] != nil {
		t.Fatal("offer failed")
	}
	q := travelRequest{Action: "confirm", Device: random(), Revision: 1}
	if s.travelAction(p, q, now.Add(6*time.Minute))["error"] == nil {
		t.Fatal("expired code accepted")
	}
	if s.handle(Request{ID: id, Action: "open", Client: "desktop-session1"}, true, now)["lease"] == nil {
		t.Fatal("pending offer blocked PC")
	}
	if s.offer(p, now)["error"] == nil || s.travelAction(p, q, now)["error"] == nil {
		t.Fatal("active writer displaced")
	}
	if err := os.WriteFile(filepath.Join(s.dir, id, "travel.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := newServer(s.dir, testIPs); err == nil {
		t.Fatal("damaged lock must not silently unlock")
	}
}
