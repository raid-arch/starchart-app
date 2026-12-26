// The companion runs only on the author's Windows PC. No cloud storage.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"
)

//go:embed bridge.html index.html home.js home.css icon-192.png icon-180.png icon-512.png hoshizu.ico
var assets embed.FS

const port = "48762"
const ttl = 18 * time.Second

type Work struct {
	PhoneSequence int             `json:"phoneSequence,omitempty"`
	Name          string          `json:"name"`
	Mode          string          `json:"mode"`
	Edition       string          `json:"edition"`
	Graph         json.RawMessage `json:"graph"`
}
type Request struct {
	Action   string
	Code     string
	ID       string
	Client   string
	Lease    string
	Revision int
	Work     *Work
}
type Entry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision int    `json:"revision"`
	Owner    string `json:"owner"`
}
type project struct {
	travel         trip
	offerUntil     time.Time
	phoneSequence  int
	requestedUntil time.Time
	Entry
	holder, lease, waiting         string
	expires, waitUntil, lastBackup time.Time
}
type server struct {
	mu             sync.Mutex
	dir, key, code string
	updateStatus   string
	attempts       int
	codeUntil      time.Time
	hosts          map[string]bool
	phones         []string
	projects       map[string]*project
	page           string
}

func random() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func asset(name string) string {
	data, err := assets.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(data)
}
func newServer(dir string, ips []string) (*server, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	keyFile := filepath.Join(dir, "access.key")
	key, err := os.ReadFile(keyFile)
	if os.IsNotExist(err) {
		key = []byte(random())
		err = os.WriteFile(keyFile, key, 0600)
	}
	if err != nil || len(key) != 48 {
		return nil, fmt.Errorf("cannot read server key in %s", dir)
	}
	s := &server{dir: dir, key: string(key), projects: map[string]*project{}, hosts: map[string]bool{}}
	for _, ip := range ips {
		host := net.JoinHostPort(ip, port)
		s.hosts[host] = true
		if ip != "127.0.0.1" {
			s.phones = append(s.phones, "http://"+host+"/")
		}
	}
	// Only local assets run on the authenticated origin.
	var lines []string
	for _, line := range strings.Split(asset("index.html"), "\n") {
		if strings.Contains(line, "<script src=\"https:") || strings.Contains(line, "<link ") && strings.Contains(line, "https:") {
			continue
		}
		lines = append(lines, line)
	}
	page := strings.Replace(strings.Join(lines, "\n"), "</head>", "<style>"+asset("home.css")+"</style></head>", 1)
	s.page = strings.Replace(page, "/* HOME_SERVER */", asset("home.js"), 1)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		id := entry.Name()
		if !entry.IsDir() || len(id) != 48 {
			continue
		}
		if _, err := hex.DecodeString(id); err != nil {
			continue
		}
		files, err := os.ReadDir(filepath.Join(dir, id))
		if err != nil {
			return nil, err
		}
		p := &project{Entry: Entry{ID: id}}
		for _, f := range files {
			var n int
			if _, err := fmt.Sscanf(f.Name(), "%d.json", &n); err == nil && f.Name() == filename(n) && n > p.Revision {
				p.Revision = n
			}
		}
		if p.Revision == 0 {
			continue
		}
		data, err := os.ReadFile(s.path(p))
		if err != nil {
			return nil, err
		}
		var w Work
		if json.Unmarshal(data, &w) != nil || !valid(&w) {
			return nil, fmt.Errorf("cannot read %s", s.path(p))
		}
		p.Name = w.Name
		if err := s.loadTrip(p, w.PhoneSequence); err != nil {
			return nil, err
		}
		s.projects[id] = p
	}
	return s, nil
}
func filename(n int) string              { return fmt.Sprintf("%012d.json", n) }
func (s *server) path(p *project) string { return filepath.Join(s.dir, p.ID, filename(p.Revision)) }
func valid(w *Work) bool {
	if w == nil || strings.TrimSpace(w.Name) == "" || len(w.Name) > 1024 {
		return false
	}
	var g struct{ Nodes, Links []json.RawMessage }
	return json.Unmarshal(w.Graph, &g) == nil && g.Nodes != nil && g.Links != nil
}

// Never modify the previous revision in place. Keep periodic snapshots and
// the last good version even if Windows stops during a write.
func (s *server) save(p *project, w *Work, now time.Time) error {
	dir := filepath.Join(s.dir, p.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".save-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(w)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(dir, filename(p.Revision+1))); err != nil {
		return err
	}
	p.Revision++
	p.Name = w.Name
	if p.Revision > 2 {
		if now.Sub(p.lastBackup) < 5*time.Minute {
			os.Remove(filepath.Join(dir, filename(p.Revision-2)))
		} else {
			p.lastBackup = now
			files, e := os.ReadDir(dir)
			if e == nil {
				var old []string
				for _, f := range files {
					var n int
					if _, e := fmt.Sscanf(f.Name(), "%d.json", &n); e == nil && f.Name() == filename(n) {
						old = append(old, f.Name())
					}
				}
				for len(old) > 22 {
					os.Remove(filepath.Join(dir, old[0]))
					old = old[1:]
				}
			}
		}
	}
	return nil
}
func (p *project) expire(now time.Time) {
	if p.travel.Active {
		p.Owner = awayLabel
		return
	}
	if !now.Before(p.expires) {
		p.holder = ""
		p.lease = ""
		p.Owner = ""
	}
	if !now.Before(p.waitUntil) {
		p.waiting = ""
	}
}

type result map[string]any

func fail(msg string) result { return result{"error": msg} }

// Called under the same mutex for claims, conditional writes and handoff.
func (s *server) handle(q Request, pc bool, now time.Time) result {
	if q.Action == "pair" && pc {
		s.code = random()[:12]
		s.attempts = 5
		s.codeUntil = now.Add(5 * time.Minute)
		var codes []result
		for _, url := range s.phones {
			link := url + "#pair=" + s.code
			image, err := qrcode.Encode(link, qrcode.Medium, 300)
			if err != nil {
				return fail("QRコードを作成できませんでした。")
			}
			codes = append(codes, result{"url": link, "src": "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)})
		}
		return result{"codes": codes, "code": s.code}
	}
	if q.Action == "list" {
		list := []Entry{}
		for _, p := range s.projects {
			p.expire(now)
			list = append(list, p.Entry)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		return result{"projects": list, "pc": pc, "version": appVersion, "update": s.updateStatus}
	}
	if q.Action == "create" {
		if !valid(q.Work) {
			return fail("作品の形式を確認してください。")
		}
		p := &project{Entry: Entry{ID: random()}}
		if err := s.save(p, q.Work, now); err != nil {
			return fail("作品を保存できません。PCの空き容量を確認してください。")
		}
		s.projects[p.ID] = p
		return result{"id": p.ID}
	}
	p := s.projects[q.ID]
	if q.Action == "offer" && pc && p != nil {
		return s.offer(p, now)
	}
	if p == nil || len(q.Client) < 16 || len(q.Client) > 100 {
		return fail("作品が見つかりません。")
	}
	p.expire(now)
	if p.travel.Active {
		if q.Action == "sync" || q.Action == "release" || q.Action == "resume" {
			return result{"lost": true}
		}
		if q.Action == "take" && pc {
			p.requestedUntil = now.Add(ttl)
		}
		if q.Action != "open" && q.Action != "read" && q.Action != "take" {
			return fail("スマホに持ち出し中です。")
		}
		q.Action = "read"
	}
	switch q.Action {
	case "resume":
		// A sleeping tab can continue only if no writer or pending claimant
		// appeared and its copy still matches the durable revision.
		if p.holder != "" || p.waiting != "" || q.Revision != p.Revision {
			return result{"lost": true}
		}
		fallthrough
	case "open", "take":
		if p.holder == "" && (p.waiting == "" || p.waiting == q.Client) {
			p.holder = q.Client
			p.waiting = ""
			p.lease = random()
			p.expires = now.Add(ttl)
			p.Owner = "スマホ・別端末"
			if pc {
				p.Owner = "PC"
			}
		} else if q.Action == "take" && p.holder != q.Client && (p.waiting == "" || p.waiting == q.Client) {
			p.waiting = q.Client
			p.waitUntil = now.Add(ttl)
		}
	case "read":
	case "sync", "release":
		if p.holder != q.Client || p.lease == "" || q.Lease != p.lease || q.Revision != p.Revision {
			return result{"lost": true}
		}
		if q.Work != nil {
			if !valid(q.Work) {
				return fail("作品の形式を確認してください。")
			}
			if err := s.save(p, q.Work, now); err != nil {
				return fail("PCに保存できません。空き容量を確認してください。")
			}
		}
		p.expires = now.Add(ttl)
		if q.Action == "release" {
			p.expires = now
			p.expire(now)
		}
	default:
		return fail("未対応の操作です。")
	}
	r := result{"away": p.travel.Active, "pc": pc, "revision": p.Revision, "owner": p.Owner, "waiting": p.waiting == q.Client}
	if p.holder == q.Client {
		r["lease"] = p.lease
		r["handoff"] = p.waiting != ""
	}
	if (q.Action == "open" || q.Action == "take" || q.Action == "read") && q.Revision != p.Revision {
		b, err := os.ReadFile(s.path(p))
		if err != nil {
			return fail("PCの原稿を読み込めません。")
		}
		r["work"] = json.RawMessage(b)
	}
	return r
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	peer := net.ParseIP(ip)
	pc := peer.IsLoopback()
	if !s.hosts[r.Host] || (!pc && !peer.IsPrivate()) {
		http.Error(w, "Private network only", 403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.HasPrefix(r.URL.Path, "/pocket/") {
		s.pocketHTTP(w, r)
		return
	}
	nonce := random()
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'unsafe-inline'; manifest-src 'self'; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Method == "GET" {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, strings.ReplaceAll(s.page, "<script>", "<script nonce=\""+nonce+"\">"))
		case "/pocket-bridge":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, strings.ReplaceAll(asset("bridge.html"), "<script>", "<script nonce=\""+nonce+"\">"))
		case "/manifest.json":
			w.Header().Set("Content-Type", "application/manifest+json")
			json.NewEncoder(w).Encode(result{"name": "星図", "short_name": "星図", "start_url": "/", "scope": "/", "display": "standalone", "theme_color": "#10192c", "background_color": "#0a1120", "icons": []result{
				{"src": "/icon-192.png", "sizes": "192x192", "type": "image/png"}, {"src": "/icon-512.png", "sizes": "512x512", "type": "image/png"},
			}})
		case "/icon-180.png", "/icon-192.png", "/icon-512.png":
			w.Header().Set("Content-Type", "image/png")
			io.WriteString(w, asset(r.URL.Path[1:]))
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.URL.Path != "/api" || r.Method != "POST" || r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "Forbidden", 403)
		return
	}
	auth := r.Header.Get("Authorization") == "Bearer "+s.key
	limit := int64(1024)
	if auth {
		limit = 16 << 20
	}
	var q Request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(&q) != nil {
		http.Error(w, "Invalid input", 400)
		return
	}
	s.mu.Lock()
	var out result
	now := time.Now()
	if !auth {
		if q.Action != "join" || s.code == "" || q.Code != s.code || !now.Before(s.codeUntil) {
			if q.Action == "join" {
				s.attempts--
				if s.attempts <= 0 {
					s.code = ""
				}
			}
			s.mu.Unlock()
			http.Error(w, "Pairing required", 401)
			return
		}
		s.code = ""
		out = result{"key": s.key}
	} else {
		out = s.handle(q, pc, now)
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
func run(app func(*server, *http.Server) error) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		config = d
	}
	dir := filepath.Join(config, "HoshizuServer")
	ips := []string{"127.0.0.1"}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	for _, a := range addrs {
		ip, _, _ := net.ParseCIDR(a.String())
		if ip.To4() != nil && ip.IsPrivate() {
			ips = append(ips, ip.String())
		}
	}
	var listeners []net.Listener
	var available []string
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16384}
	for _, ip := range ips {
		l, err := net.Listen("tcp4", net.JoinHostPort(ip, port))
		if err != nil {
			if ip == "127.0.0.1" {
				return err
			}
			log.Println(err)
			continue
		}
		listeners = append(listeners, l)
		available = append(available, ip)
	}
	s, err := newServer(dir, available)
	if err != nil {
		return err
	}
	srv.Handler = s
	for _, l := range listeners {
		go func() { log.Println(srv.Serve(l)) }()
	}
	return app(s, srv)
}
