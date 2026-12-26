package main

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
)

const pocketOrigin = "https://raid-arch.github.io"
const pocketURL = pocketOrigin + "/starchart-app/pocket/"
const awayLabel = "スマホ持ち出し中"

// The ordinary editor's short lease cannot represent a phone that will be
// offline overnight. This reservation lives separately from exported works.
type trip struct {
	Secret string
	Device string
	Base   int
	Active bool
}
type travelRequest struct {
	Action, Device     string
	Revision, Sequence int
	Work               *Work
}

func (s *server) loadTrip(p *project, seq int) error {
	data, err := os.ReadFile(filepath.Join(s.dir, p.ID, "travel.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var t trip
	if json.Unmarshal(data, &t) != nil || len(t.Device) != 48 || len(t.Secret) != 64 || t.Base < 1 || t.Base > p.Revision {
		return fmt.Errorf("invalid travel record for %s", p.Name)
	}
	p.travel = t
	if t.Active {
		p.Owner = awayLabel
		if p.Revision > t.Base {
			p.phoneSequence = seq
		}
	}
	return nil
}
func (s *server) setTrip(p *project, t trip) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	dir := filepath.Join(s.dir, p.ID)
	if err := stageFile(dir, filepath.Join(dir, "travel.json"), raw); err != nil {
		return err
	}
	p.travel = t
	p.Owner = ""
	p.waiting = ""
	p.holder = ""
	p.lease = ""
	p.requestedUntil = time.Time{}
	if t.Active {
		p.Owner = awayLabel
		p.phoneSequence = 0
	}
	return nil
}

func (s *server) offer(p *project, now time.Time) result {
	p.expire(now)
	if p.holder != "" || p.waiting != "" {
		return fail("編集画面で保存後、作品一覧に戻ってからお試しください。")
	}
	if len(s.phones) == 0 {
		return fail("自宅のWi-Fiに接続し、星図を起動し直してください。")
	}
	if !p.travel.Active {
		p.travel = trip{Secret: random() + random()[:16], Base: p.Revision}
		p.offerUntil = now.Add(5 * time.Minute)
	}
	var codes []result
	for _, addr := range s.phones {
		host := strings.TrimSuffix(strings.TrimPrefix(addr, "http://"), ":"+port+"/")
		// Never put credentials or a manuscript in an HTTP request to the site.
		link := pocketURL + "#" + host + "/" + p.ID + "/" + p.travel.Secret
		image, err := qrcode.Encode(link, qrcode.Medium, 384)
		if err != nil {
			return fail("QRコードを作成できませんでした。")
		}
		codes = append(codes, result{"host": host, "src": "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)})
	}
	return result{"codes": codes, "away": p.travel.Active}
}

// Caller holds s.mu. The phone persists its initial copy before confirming.
// A retry after a lost response is safe, including across server restarts.
func (s *server) travelAction(p *project, q travelRequest, now time.Time) result {
	p.expire(now)
	t := p.travel
	if len(q.Device) != 48 || (t.Device != "" && q.Device != t.Device) {
		return fail("持ち出したスマホの元のブラウザで開いてください。")
	}
	if t.Device != "" && !t.Active {
		return result{"returned": true}
	}
	if !t.Active {
		if t.Secret == "" || !now.Before(p.offerUntil) || p.Revision != t.Base {
			return fail("PCで持ち出し用QRコードを再発行してください。")
		}
		if p.holder != "" || p.waiting != "" {
			return fail("ほかの端末で編集中です。先に作品一覧に戻ってください。")
		}
		switch q.Action {
		case "fetch":
			b, err := os.ReadFile(s.path(p))
			if err != nil {
				return fail("PCの作品を読み込めません。")
			}
			return result{"work": json.RawMessage(b), "revision": p.Revision}
		case "confirm":
			if q.Revision != p.Revision {
				return fail("原稿が変わりました。もう一度持ち出してください。")
			}
			t.Active = true
			t.Device = q.Device
			if err := s.setTrip(p, t); err != nil {
				return fail("編集権を保存できません。PCの容量を確認してください。")
			}
		default:
			return fail("持ち出し手続きを完了してください。")
		}
	}
	switch q.Action {
	case "fetch", "confirm", "status":
	case "save":
		if q.Sequence <= 0 || !valid(q.Work) {
			return fail("原稿の内容を確認してください。")
		}
		if q.Sequence > p.phoneSequence {
			q.Work.PhoneSequence = q.Sequence
			if err := s.save(p, q.Work, now); err != nil {
				return fail("PCに保存できません。空き容量を確認してください。")
			}
			p.phoneSequence = q.Sequence
		}
	case "return":
		if q.Sequence != p.phoneSequence {
			return fail("最新の原稿がPCに保存されていません。")
		}
		t.Active = false
		if err := s.setTrip(p, t); err != nil {
			return fail("編集権を戻せません。もう一度お試しください。")
		}
		return result{"returned": true}
	default:
		return fail("未対応の操作です。")
	}
	return result{"active": true, "saved": p.phoneSequence, "requested": now.Before(p.requestedUntil)}
}

// Only the dedicated encrypted endpoint accepts requests from the offline
// editor. A different Wi-Fi may have a host at the same address. Authenticate
// every reply against the original request nonce before acknowledging a save.
func (s *server) pocketHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != pocketOrigin && origin != "http://"+r.Host {
		http.Error(w, "forbidden", 403)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Allow-Private-Network", "true")
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<20))
	if err != nil || len(raw) < 28 {
		http.Error(w, "invalid message", 400)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/pocket/")
	s.mu.Lock()
	p := s.projects[id]
	if p == nil || len(p.travel.Secret) != 64 {
		s.mu.Unlock()
		http.Error(w, "unavailable", 403)
		return
	}
	secret := p.travel.Secret
	s.mu.Unlock()
	key, err := hex.DecodeString(secret)
	if err != nil {
		http.Error(w, "invalid", 403)
		return
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		http.Error(w, "invalid", 403)
		return
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		http.Error(w, "invalid", 403)
		return
	}
	iv := raw[:gcm.NonceSize()]
	body, err := gcm.Open(nil, iv, raw[len(iv):], []byte(id))
	var q travelRequest
	if err != nil || json.Unmarshal(body, &q) != nil {
		http.Error(w, "invalid", 403)
		return
	}
	s.mu.Lock()
	out := fail("このコードは無効です。")
	if p.travel.Secret == secret {
		out = s.travelAction(p, q, time.Now())
	}
	s.mu.Unlock()
	msg, err := json.Marshal(out)
	if err != nil {
		http.Error(w, "invalid", 500)
		return
	}
	nonce, _ := hex.DecodeString(random()[:24])
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(gcm.Seal(nonce, nonce, msg, iv))
}
