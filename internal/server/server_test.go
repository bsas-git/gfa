package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"gfa/internal/store"
)

type cl struct {
	t   *testing.T
	ts  *httptest.Server
	sid string
}

func setup(t *testing.T) (*store.Store, *httptest.Server) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	web := fstest.MapFS{"index.html": {Data: []byte("app")}, "login.html": {Data: []byte("login")}, "gfa-shim.js": {Data: []byte("//")}}
	ts := httptest.NewServer(New(st, web, false).Handler())
	t.Cleanup(ts.Close)
	return st, ts
}

func (c *cl) do(method, path string, body any) (int, map[string]any) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, c.ts.URL+path, rd)
	req.Header.Set("X-GFA", "1")
	if c.sid != "" {
		req.AddCookie(&http.Cookie{Name: cookie, Value: c.sid})
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer r.Body.Close()
	var m map[string]any
	json.NewDecoder(r.Body).Decode(&m)
	for _, ck := range r.Cookies() {
		if ck.Name == cookie && ck.Value != "" {
			c.sid = ck.Value
		}
	}
	return r.StatusCode, m
}

func login(t *testing.T, ts *httptest.Server, l, p string) *cl {
	c := &cl{t: t, ts: ts}
	if code, _ := c.do("POST", "/api/login", map[string]string{"login": l, "password": p}); code != 200 {
		t.Fatalf("login %s: %d", l, code)
	}
	return c
}

func TestAuthAndRules(t *testing.T) {
	st, ts := setup(t)
	st.AddUser("", "adm", "Adm", "senha123", true)
	st.AddUser("", "op", "Operador", "senha123", false)
	st.AddUser("", "co", "Consulta", "senha123", false)

	anon := &cl{t: t, ts: ts}
	if code, _ := anon.do("GET", "/api/doc?path=config/x", nil); code != 401 {
		t.Fatal("anônimo deveria receber 401", code)
	}
	if code, _ := anon.do("POST", "/api/login", map[string]string{"login": "adm", "password": "x"}); code != 401 {
		t.Fatal("senha errada", code)
	}
	adm := login(t, ts, "adm", "senha123")
	op := login(t, ts, "op", "senha123")
	co := login(t, ts, "co", "senha123")

	put := func(c *cl, p string, v any) int {
		code, _ := c.do("PUT", "/api/doc?path="+p, map[string]any{"data": v})
		return code
	}
	if put(adm, "config/municipios", map[string]any{"items": []any{}}) != 200 {
		t.Fatal("admin deve gravar config")
	}
	if put(adm, "perfis/op", map[string]any{"uid": "op", "perfil": "operador"}) != 200 {
		t.Fatal("admin grava perfis")
	}
	if put(op, "config/municipios", map[string]any{}) != 403 {
		t.Fatal("operador não grava config")
	}
	if put(op, "perfis/op", map[string]any{"perfil": "administrador"}) != 403 {
		t.Fatal("operador não se promove")
	}
	if put(op, "ip/202609", map[string]any{"comp": "202609"}) != 200 {
		t.Fatal("operador grava ip")
	}
	if put(co, "ip/202610", map[string]any{"comp": "202610"}) != 403 {
		t.Fatal("consulta não grava ip")
	}
	if code, m := co.do("GET", "/api/doc?path=ip/202609", nil); code != 200 || m["exists"] != true {
		t.Fatal("consulta lê ip", code)
	}
	if put(op, "auditoria/op/ev/1", map[string]any{"events": []any{}}) != 200 {
		t.Fatal("grava a própria auditoria")
	}
	if put(op, "auditoria/adm/ev/1", map[string]any{"events": []any{}}) != 403 {
		t.Fatal("não grava auditoria alheia")
	}
	if code, _ := op.do("POST", "/api/query", map[string]any{"path": "auditoria"}); code != 403 {
		t.Fatal("só admin lista auditoria", code)
	}
	if code, _ := adm.do("POST", "/api/query", map[string]any{"path": "auditoria/op/ev"}); code != 200 {
		t.Fatal("admin lê auditoria")
	}
	if put(op, "senhas/op", map[string]any{"hash": "x"}) != 200 || put(op, "senhas/adm", map[string]any{"hash": "x"}) != 403 {
		t.Fatal("senha de confirmação: só a própria")
	}
	if code, _ := op.do("GET", "/api/export", nil); code != 403 {
		t.Fatal("export só admin")
	}
	// bloqueado
	put(adm, "perfis/co", map[string]any{"uid": "co", "perfil": "bloqueado"})
	if code, _ := co.do("GET", "/api/doc?path=ip/202609", nil); code != 403 {
		t.Fatal("bloqueado não lê dados", code)
	}
	if code, _ := co.do("GET", "/api/doc?path=perfis/co", nil); code != 200 {
		t.Fatal("bloqueado lê o próprio perfil")
	}
	// CSRF: sem cabeçalho
	req, _ := http.NewRequest("PUT", ts.URL+"/api/doc?path=ip/x", bytes.NewReader([]byte(`{"data":{}}`)))
	req.AddCookie(&http.Cookie{Name: cookie, Value: op.sid})
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != 403 {
		t.Fatal("PUT sem X-GFA deveria ser 403")
	}
	// logout invalida
	op.do("POST", "/api/logout", nil)
	if code, _ := (&cl{t: t, ts: ts, sid: op.sid}).do("GET", "/api/me", nil); code != 401 {
		t.Fatal("sessão deveria ter sido encerrada")
	}
	// index redireciona sem sessão
	if code, _ := anon.do("GET", "/", nil); code != 303 {
		t.Fatal("index sem sessão deve redirecionar", code)
	}
}

func TestDesktopMode(t *testing.T) {
	st, _ := setup(t)
	u, err := st.EnsureLocalUser()
	if err != nil || !u.Owner {
		t.Fatal(err, u)
	}
	var saved string
	srv := New(st, fstest.MapFS{"index.html": {Data: []byte("app")}}, false)
	srv.Desktop(u, "/x/gfa.db", func(name string, data []byte) (string, error) {
		saved = name + ":" + string(data)
		return "/tmp/" + name, nil
	})
	ts2 := httptest.NewServer(srv.Handler())
	defer ts2.Close()
	c := &cl{t: t, ts: ts2}
	code, m := c.do("GET", "/api/me", nil)
	if code != 200 || m["desktop"] != true || m["perfil"] != "administrador" || m["dbPath"] != "/x/gfa.db" {
		t.Fatal("me no modo desktop", code, m)
	}
	if code, _ := c.do("PUT", "/api/doc?path=ip/202609", map[string]any{"data": map[string]any{"a": 1}}); code != 200 {
		t.Fatal("grava sem login", code)
	}
	req, _ := http.NewRequest("POST", ts2.URL+"/api/save?filename=a.json", bytes.NewReader([]byte("xyz")))
	req.Header.Set("X-GFA", "1")
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != 200 || saved != "a.json:xyz" {
		t.Fatal("save", err, saved)
	}
	if code, m := c.do("POST", "/api/import", map[string]any{"dados": map[string]any{"cip/x": map[string]any{"v": 1}}}); code != 200 || m["importados"] != float64(1) {
		t.Fatal("import", code, m)
	}
}
