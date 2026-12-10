// Package server expõe a API HTTP do GFA: autenticação por sessão, armazenamento de
// documentos (com as mesmas regras de acesso do artefato) e eventos em tempo real (SSE).
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"gfa/internal/store"
)

const cookie = "gfa_sid"

type Server struct {
	st     *store.Store
	web    fs.FS
	secure bool
	ttl    time.Duration
	mu     sync.Mutex
	subs   map[*sub]struct{}

	// modo desktop: sem login (usuário local fixo) e gravação de arquivos por diálogo nativo
	local  *store.User
	dbPath string
	save   SaveFunc
}

// SaveFunc grava um arquivo escolhido pelo usuário (diálogo "Salvar como"); devolve o caminho gravado.
type SaveFunc func(filename string, data []byte) (string, error)

// Desktop ativa o modo desktop: todas as requisições valem como o usuário local.
func (s *Server) Desktop(u *store.User, dbPath string, save SaveFunc) {
	s.local, s.dbPath, s.save = u, dbPath, save
}

type sub struct {
	ch     chan string
	client string
	u      *store.User
}

func New(st *store.Store, web fs.FS, secureCookie bool) *Server {
	return &Server{st: st, web: web, secure: secureCookie, ttl: 12 * time.Hour, subs: map[*sub]struct{}{}}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.auth(s.me))
	mux.HandleFunc("GET /api/users", s.auth(s.users))
	mux.HandleFunc("GET /api/doc", s.auth(s.getDoc))
	mux.HandleFunc("PUT /api/doc", s.auth(s.putDoc))
	mux.HandleFunc("PATCH /api/doc", s.auth(s.patchDoc))
	mux.HandleFunc("DELETE /api/doc", s.auth(s.delDoc))
	mux.HandleFunc("POST /api/query", s.auth(s.query))
	mux.HandleFunc("GET /api/events", s.auth(s.events))
	mux.HandleFunc("GET /api/export", s.auth(s.export))
	mux.HandleFunc("POST /api/import", s.auth(s.importDocs))
	mux.HandleFunc("POST /api/save", s.auth(s.saveFile))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	mux.HandleFunc("GET /login", s.page("login.html"))
	mux.HandleFunc("GET /gfa-shim.js", s.page("gfa-shim.js"))
	mux.HandleFunc("GET /{$}", s.index)
	return headers(mux)
}

func headers(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		h.ServeHTTP(w, r)
	})
}

func (s *Server) page(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(s.web, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(name, ".js") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(b)
	}
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if s.userOf(r) == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	s.page("index.html")(w, r)
}

// ---------- autenticação ----------

type ctxKey struct{}

func (s *Server) userOf(r *http.Request) *store.User {
	if s.local != nil {
		return s.local
	}
	c, err := r.Cookie(cookie)
	if err != nil {
		return nil
	}
	u, _ := s.st.SessionUser(c.Value)
	return u
}

func (s *Server) auth(h func(http.ResponseWriter, *http.Request, *store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.userOf(r)
		if u == nil {
			jerr(w, 401, "não autenticado")
			return
		}
		// CSRF: escritas exigem cabeçalho que um formulário de outro site não consegue enviar.
		if r.Method != "GET" && r.Header.Get("X-GFA") != "1" {
			jerr(w, 403, "cabeçalho X-GFA ausente")
			return
		}
		h(w, r, u)
	}
}

func jerr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func jok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

var (
	failMu sync.Mutex
	fails  = map[string][]time.Time{}
)

func tooMany(key string) bool {
	failMu.Lock()
	defer failMu.Unlock()
	cut := time.Now().Add(-10 * time.Minute)
	l := fails[key][:0]
	for _, t := range fails[key] {
		if t.After(cut) {
			l = append(l, t)
		}
	}
	fails[key] = l
	return len(l) >= 8
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Login, Password string }
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in) != nil {
		jerr(w, 400, "requisição inválida")
		return
	}
	key := strings.ToLower(in.Login)
	if tooMany(key) {
		jerr(w, 429, "muitas tentativas; aguarde alguns minutos")
		return
	}
	u, err := s.st.Authenticate(in.Login, in.Password)
	if err != nil {
		log.Println("login:", err)
		jerr(w, 500, "erro interno")
		return
	}
	if u == nil {
		failMu.Lock()
		fails[key] = append(fails[key], time.Now())
		failMu.Unlock()
		jerr(w, 401, "login ou senha incorretos")
		return
	}
	sid, err := s.st.NewSession(u.ID, s.ttl)
	if err != nil {
		jerr(w, 500, "erro interno")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: sid, Path: "/", HttpOnly: true, Secure: s.secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(s.ttl.Seconds())})
	jok(w, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookie); err == nil {
		s.st.EndSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: "", Path: "/", MaxAge: -1})
	jok(w, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u *store.User) {
	jok(w, map[string]any{"id": u.ID, "name": u.Name, "owner": u.Owner, "login": u.Login, "perfil": s.perfil(u),
		"desktop": s.local != nil, "dbPath": s.dbPath})
}

func (s *Server) users(w http.ResponseWriter, r *http.Request, u *store.User) {
	all, err := s.st.Users()
	if err != nil {
		jerr(w, 500, err.Error())
		return
	}
	type pub struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	out := make([]pub, len(all))
	for i, x := range all {
		out[i] = pub{x.ID, x.Name}
	}
	jok(w, out)
}

// ---------- regras de acesso (espelham capabilities.json) ----------

// perfil efetivo: o dono é sempre administrador; sem perfil gravado = consulta.
func (s *Server) perfil(u *store.User) string {
	if u.Owner {
		return "administrador"
	}
	raw, ok, _ := s.st.Get("perfis/" + u.ID)
	if !ok {
		return "consulta"
	}
	var d struct{ Perfil string }
	json.Unmarshal(raw, &d)
	if d.Perfil == "" {
		return "consulta"
	}
	return d.Perfil
}

// allowed decide leitura/escrita em um caminho de documento ou coleção.
func (s *Server) allowed(u *store.User, path string, write bool) bool {
	p := s.perfil(u)
	seg := strings.Split(store.Clean(path), "/")
	root := seg[0]
	self := len(seg) > 1 && seg[1] == u.ID
	admin := p == "administrador"
	switch root {
	case "perfis":
		return !write || admin
	case "senhas":
		return admin || self
	case "auditoria":
		if write {
			return self
		}
		return admin || self
	}
	if p == "bloqueado" {
		return false
	}
	if root == "config" {
		return !write || admin
	}
	return !write || p != "consulta"
}

func (s *Server) docPath(w http.ResponseWriter, r *http.Request, u *store.User, write bool) (string, bool) {
	p := store.Clean(r.URL.Query().Get("path"))
	if p == "" {
		jerr(w, 400, "path obrigatório")
		return "", false
	}
	if !s.allowed(u, p, write) {
		jerr(w, 403, "acesso negado")
		return "", false
	}
	return p, true
}

func (s *Server) getDoc(w http.ResponseWriter, r *http.Request, u *store.User) {
	p, ok := s.docPath(w, r, u, false)
	if !ok {
		return
	}
	raw, exists, err := s.st.Get(p)
	if err != nil {
		jerr(w, 500, err.Error())
		return
	}
	jok(w, map[string]any{"exists": exists, "data": raw})
}

func (s *Server) putDoc(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.write(w, r, u, func(p string, body struct {
		Data  json.RawMessage `json:"data"`
		Merge bool            `json:"merge"`
	}) error {
		return s.st.Set(p, body.Data, body.Merge)
	})
}

func (s *Server) patchDoc(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.write(w, r, u, func(p string, body struct {
		Data  json.RawMessage `json:"data"`
		Merge bool            `json:"merge"`
	}) error {
		return s.st.Update(p, body.Data)
	})
}

func (s *Server) delDoc(w http.ResponseWriter, r *http.Request, u *store.User) {
	p, ok := s.docPath(w, r, u, true)
	if !ok {
		return
	}
	if err := s.st.Delete(p); err != nil {
		jerr(w, 500, err.Error())
		return
	}
	s.publish(p, r.Header.Get("X-Client"))
	jok(w, map[string]bool{"ok": true})
}

func (s *Server) write(w http.ResponseWriter, r *http.Request, u *store.User, f func(string, struct {
	Data  json.RawMessage `json:"data"`
	Merge bool            `json:"merge"`
}) error) {
	p, ok := s.docPath(w, r, u, true)
	if !ok {
		return
	}
	var body struct {
		Data  json.RawMessage `json:"data"`
		Merge bool            `json:"merge"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&body); err != nil {
		jerr(w, 400, "JSON inválido")
		return
	}
	if err := f(p, body); err != nil {
		jerr(w, 400, err.Error())
		return
	}
	s.publish(p, r.Header.Get("X-Client"))
	jok(w, map[string]bool{"ok": true})
}

func (s *Server) query(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Path string `json:"path"`
		store.Query
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		jerr(w, 400, "JSON inválido")
		return
	}
	p := store.Clean(in.Path)
	if p == "" || !s.allowed(u, p, false) {
		jerr(w, 403, "acesso negado")
		return
	}
	docs, err := s.st.List(p, in.Query)
	if err != nil {
		jerr(w, 500, err.Error())
		return
	}
	if docs == nil {
		docs = []store.Doc{}
	}
	jok(w, map[string]any{"docs": docs})
}

func (s *Server) export(w http.ResponseWriter, r *http.Request, u *store.User) {
	if !u.Owner && s.perfil(u) != "administrador" {
		jerr(w, 403, "somente administrador")
		return
	}
	all, err := s.st.All()
	if err != nil {
		jerr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="GFA_dados_`+time.Now().Format("2006-01-02")+`.json"`)
	json.NewEncoder(w).Encode(map[string]any{"gfa": "go-sqlite", "versao": 1, "exportadoEm": time.Now().Format(time.RFC3339), "dados": all})
}

// importDocs recebe o JSON de exportação ({"dados":{caminho:doc}}); ?replace=1 apaga a base antes.
func (s *Server) importDocs(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.perfil(u) != "administrador" {
		jerr(w, 403, "somente administrador")
		return
	}
	var in struct {
		Dados map[string]json.RawMessage `json:"dados"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 512<<20)).Decode(&in); err != nil || len(in.Dados) == 0 {
		jerr(w, 400, `arquivo inválido: esperado {"dados":{...}}`)
		return
	}
	n, err := s.st.Import(in.Dados, r.URL.Query().Get("replace") == "1")
	if err != nil {
		jerr(w, 400, err.Error())
		return
	}
	jok(w, map[string]int{"importados": n})
}

// saveFile (só no modo desktop) abre o diálogo "Salvar como" do sistema e grava o corpo no arquivo escolhido.
func (s *Server) saveFile(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.save == nil {
		jerr(w, 404, "indisponível fora do modo desktop")
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 512<<20))
	if err != nil {
		jerr(w, 400, "corpo inválido")
		return
	}
	p, err := s.save(r.URL.Query().Get("filename"), data)
	if err != nil {
		jerr(w, 500, err.Error())
		return
	}
	jok(w, map[string]string{"path": p}) // path vazio = usuário cancelou
}

// ---------- eventos em tempo real ----------

func (s *Server) publish(path, client string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sb := range s.subs {
		if sb.client == client && client != "" {
			continue
		}
		if !s.allowed(sb.u, path, false) {
			continue
		}
		select {
		case sb.ch <- path:
		default: // assinante lento: descarta; o cliente ressincroniza ao reconectar
		}
	}
}

func (s *Server) events(w http.ResponseWriter, r *http.Request, u *store.User) {
	fl, ok := w.(http.Flusher)
	if !ok {
		jerr(w, 500, "streaming indisponível")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	sb := &sub{ch: make(chan string, 256), client: r.URL.Query().Get("client"), u: u}
	s.mu.Lock()
	s.subs[sb] = struct{}{}
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.subs, sb); s.mu.Unlock() }()
	fmt.Fprint(w, "retry: 2000\n\n")
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case p := <-sb.ch:
			b, _ := json.Marshal(p)
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}
