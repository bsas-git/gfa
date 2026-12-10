package store

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSetGetMergeUpdateDelete(t *testing.T) {
	s := open(t)
	if err := s.Set("config/municipios", json.RawMessage(`{"items":[{"cod":"1"}],"em":1}`), false); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("config/municipios", json.RawMessage(`{"em":2}`), true); err != nil {
		t.Fatal(err)
	}
	raw, ok, _ := s.Get("/config/municipios/")
	if !ok {
		t.Fatal("não encontrou")
	}
	var m map[string]any
	json.Unmarshal(raw, &m)
	if m["em"].(float64) != 2 || m["items"] == nil {
		t.Fatalf("merge incorreto: %s", raw)
	}
	if err := s.Update("config/naoexiste", json.RawMessage(`{}`)); err == nil {
		t.Fatal("update de inexistente deveria falhar")
	}
	if err := s.Set("config", json.RawMessage(`{}`), false); err == nil {
		t.Fatal("caminho de coleção deveria ser recusado")
	}
	s.Delete("config/municipios")
	if _, ok, _ := s.Get("config/municipios"); ok {
		t.Fatal("não apagou")
	}
}

func TestListFilterOrder(t *testing.T) {
	s := open(t)
	for i, c := range []string{"a", "b", "c"} {
		s.Set("cip/"+c, json.RawMessage(`{"comp":"202609","n":`+string(rune('1'+i))+`,"v":10.5}`), false)
	}
	s.Set("cip/d", json.RawMessage(`{"comp":"202610","n":9}`), false)
	s.Set("cip/d/sub/x", json.RawMessage(`{"n":1}`), false)
	l, _ := s.List("cip", Query{Where: [][3]any{{"comp", "==", "202609"}}, Order: [][2]string{{"n", "desc"}}})
	if len(l) != 3 || l[0].ID != "c" {
		t.Fatalf("filtro/ordem: %+v", l)
	}
	l, _ = s.List("cip", Query{Limit: 2})
	if len(l) != 2 {
		t.Fatalf("limit: %d", len(l))
	}
	l, _ = s.List("cip", Query{Where: [][3]any{{"n", ">=", 3.0}}})
	if len(l) != 2 {
		t.Fatalf(">=: %d", len(l))
	}
	l, _ = s.List("cip", Query{Where: [][3]any{{"comp", "in", []any{"202610"}}}})
	if len(l) != 1 || l[0].ID != "d" {
		t.Fatalf("in: %+v", l)
	}
	if l, _ = s.List("cip/d/sub", Query{}); len(l) != 1 {
		t.Fatalf("subcoleção: %d", len(l))
	}
}

func TestBigNumberKept(t *testing.T) {
	s := open(t)
	s.Set("a/b", json.RawMessage(`{"conta":4000000497,"v":1234567.89}`), false)
	s.Set("a/b", json.RawMessage(`{"x":1}`), true)
	raw, _, _ := s.Get("a/b")
	var m map[string]json.Number
	json.Unmarshal(raw, &m)
	if m["conta"].String() != "4000000497" || m["v"].String() != "1234567.89" {
		t.Fatalf("número alterado: %s", raw)
	}
}

func TestUsersAndSessions(t *testing.T) {
	s := open(t)
	if err := s.AddUser("", "Ana", "Ana Silva", "segredo1", true); err != nil {
		t.Fatal(err)
	}
	if err := s.AddUser("", "ana", "x", "segredo1", false); err == nil {
		t.Fatal("login duplicado (case-insensitive) deveria falhar")
	}
	if u, _ := s.Authenticate("ana", "errada"); u != nil {
		t.Fatal("senha errada autenticou")
	}
	u, _ := s.Authenticate("ANA", "segredo1")
	if u == nil || u.ID != "ana" || !u.Owner {
		t.Fatalf("auth: %+v", u)
	}
	sid, _ := s.NewSession(u.ID, time.Hour)
	if got, _ := s.SessionUser(sid); got == nil || got.Name != "Ana Silva" {
		t.Fatal("sessão")
	}
	s.SetActive("ana", false)
	if got, _ := s.SessionUser(sid); got != nil {
		t.Fatal("usuário inativo com sessão válida")
	}
}

func TestImportReplace(t *testing.T) {
	s := open(t)
	s.Set("x/1", json.RawMessage(`{"a":1}`), false)
	n, err := s.Import(map[string]json.RawMessage{"y/1": json.RawMessage(`{"b":2}`)}, true)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, ok, _ := s.Get("x/1"); ok {
		t.Fatal("replace não limpou")
	}
}
