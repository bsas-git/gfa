// Package store guarda os documentos JSON do GFA (mesmo modelo de caminhos do
// artefato: "ip/202609", "predios/202609_123", ...) em SQLite, além de usuários e sessões.
package store

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gfa/internal/sqlite"
)

type Store struct{ db *sqlite.DB }

type Doc struct {
	ID   string          `json:"id"`
	Data json.RawMessage `json:"data"`
}

type User struct {
	ID    string `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Owner bool   `json:"owner"`
}

const schema = `
CREATE TABLE IF NOT EXISTS docs(
  path    TEXT PRIMARY KEY,
  parent  TEXT NOT NULL,
  id      TEXT NOT NULL,
  data    TEXT NOT NULL CHECK(json_valid(data)),
  updated INTEGER NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS docs_parent ON docs(parent, id);
CREATE TABLE IF NOT EXISTS users(
  id     TEXT PRIMARY KEY,
  login  TEXT NOT NULL UNIQUE COLLATE NOCASE,
  name   TEXT NOT NULL,
  owner  INTEGER NOT NULL DEFAULT 0,
  pass   TEXT NOT NULL,
  active INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS sessions(
  sid     TEXT PRIMARY KEY,
  uid     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires INTEGER NOT NULL
);`

func Open(path string) (*Store, error) {
	db, err := sqlite.Open(path)
	if err != nil {
		return nil, err
	}
	for _, q := range strings.Split(schema, ";") {
		if strings.TrimSpace(q) == "" {
			continue
		}
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func Clean(p string) string { return strings.Trim(p, "/") }

func split(p string) (parent, id string) {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i], p[i+1:]
	}
	return "", p
}

// Parent devolve o caminho da coleção que contém o documento.
func Parent(p string) string { a, _ := split(Clean(p)); return a }

// ---------- documentos ----------

func (s *Store) Get(path string) (json.RawMessage, bool, error) {
	path = Clean(path)
	r, err := s.db.Query("SELECT data FROM docs WHERE path=?", path)
	if err != nil || len(r) == 0 {
		return nil, false, err
	}
	return json.RawMessage(r[0][0].(string)), true, nil
}

func decode(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("documento deve ser um objeto JSON")
	}
	return m, nil
}

// Set grava o documento. Com merge, mescla (raso) sobre o existente.
func (s *Store) Set(path string, data json.RawMessage, merge bool) error {
	path = Clean(path)
	if len(strings.Split(path, "/"))%2 != 0 {
		return errors.New("caminho de documento deve ter número par de segmentos")
	}
	return s.db.Tx(func(t *sqlite.Tx) error {
		nv, err := decode(data)
		if err != nil {
			return err
		}
		if merge {
			if r, _ := t.Query("SELECT data FROM docs WHERE path=?", path); len(r) > 0 {
				old, _ := decode([]byte(r[0][0].(string)))
				for k, v := range nv {
					old[k] = v
				}
				nv = old
			}
		}
		return put(t, path, nv)
	})
}

// Update mescla sobre documento existente; erro se não existir.
func (s *Store) Update(path string, data json.RawMessage) error {
	path = Clean(path)
	return s.db.Tx(func(t *sqlite.Tx) error {
		r, err := t.Query("SELECT data FROM docs WHERE path=?", path)
		if err != nil {
			return err
		}
		if len(r) == 0 {
			return fmt.Errorf("documento inexistente: %s", path)
		}
		old, _ := decode([]byte(r[0][0].(string)))
		nv, err := decode(data)
		if err != nil {
			return err
		}
		for k, v := range nv {
			old[k] = v
		}
		return put(t, path, old)
	})
}

func put(t *sqlite.Tx, path string, m map[string]any) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	parent, id := split(path)
	_, err = t.Exec(`INSERT INTO docs(path,parent,id,data,updated) VALUES(?,?,?,?,?)
		ON CONFLICT(path) DO UPDATE SET data=excluded.data, updated=excluded.updated`, path, parent, id, string(b), time.Now().UnixMilli())
	return err
}

func (s *Store) Delete(path string) error {
	_, err := s.db.Exec("DELETE FROM docs WHERE path=?", Clean(path))
	return err
}

type Query struct {
	Where [][3]any    `json:"where"` // [campo, op, valor]
	Order [][2]string `json:"order"` // [campo, "asc"|"desc"]
	Limit int         `json:"limit"`
}

func (s *Store) List(col string, q Query) ([]Doc, error) {
	col = Clean(col)
	rows, err := s.db.Query("SELECT id,data FROM docs WHERE parent=? ORDER BY id", col)
	if err != nil {
		return nil, err
	}
	type item struct {
		d Doc
		m map[string]any
	}
	var items []item
	for _, r := range rows {
		raw := json.RawMessage(r[1].(string))
		var m map[string]any
		if len(q.Where) > 0 || len(q.Order) > 0 {
			m, _ = decode(raw)
		}
		it := item{Doc{ID: r[0].(string), Data: raw}, m}
		ok := true
		for _, w := range q.Where {
			f, _ := w[0].(string)
			op, _ := w[1].(string)
			if !match(field(m, f), op, w[2]) {
				ok = false
				break
			}
		}
		if ok {
			items = append(items, it)
		}
	}
	if len(q.Order) > 0 {
		sort.SliceStable(items, func(i, j int) bool {
			for _, o := range q.Order {
				c := cmp(field(items[i].m, o[0]), field(items[j].m, o[0]))
				if c == 0 {
					continue
				}
				if o[1] == "desc" {
					return c > 0
				}
				return c < 0
			}
			return false
		})
	}
	if q.Limit > 0 && len(items) > q.Limit {
		items = items[:q.Limit]
	}
	out := make([]Doc, len(items))
	for i, it := range items {
		out[i] = it.d
	}
	return out, nil
}

func field(m map[string]any, path string) any {
	var cur any = m
	for _, k := range strings.Split(path, ".") {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

func norm(v any) any {
	if n, ok := v.(json.Number); ok {
		f, _ := n.Float64()
		return f
	}
	return v
}

func cmp(a, b any) int {
	a, b = norm(a), norm(b)
	switch x := a.(type) {
	case float64:
		if y, ok := b.(float64); ok {
			switch {
			case x < y:
				return -1
			case x > y:
				return 1
			}
			return 0
		}
	case string:
		if y, ok := b.(string); ok {
			return strings.Compare(x, y)
		}
	case bool:
		if y, ok := b.(bool); ok && x == y {
			return 0
		}
	case nil:
		if b == nil {
			return 0
		}
	}
	return 2 // incomparável
}

func match(a any, op string, b any) bool {
	a, b = norm(a), norm(b)
	switch op {
	case "==":
		return cmp(a, b) == 0
	case "!=":
		return cmp(a, b) != 0
	case "<":
		c := cmp(a, b)
		return c == -1
	case "<=":
		c := cmp(a, b)
		return c == -1 || c == 0
	case ">":
		return cmp(a, b) == 1
	case ">=":
		c := cmp(a, b)
		return c == 1 || c == 0
	case "in", "not-in":
		l, ok := b.([]any)
		if !ok {
			return false
		}
		found := false
		for _, v := range l {
			if cmp(a, v) == 0 {
				found = true
				break
			}
		}
		return found == (op == "in")
	case "array-contains":
		l, ok := a.([]any)
		if !ok {
			return false
		}
		for _, v := range l {
			if cmp(v, b) == 0 {
				return true
			}
		}
	}
	return false
}

// All devolve todos os documentos (path→data), para exportação.
func (s *Store) All() (map[string]json.RawMessage, error) {
	rows, err := s.db.Query("SELECT path,data FROM docs ORDER BY path")
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(rows))
	for _, r := range rows {
		out[r[0].(string)] = json.RawMessage(r[1].(string))
	}
	return out, nil
}

// Import grava vários documentos numa única transação; replace apaga os existentes antes.
func (s *Store) Import(docs map[string]json.RawMessage, replace bool) (int, error) {
	n := 0
	err := s.db.Tx(func(t *sqlite.Tx) error {
		if replace {
			if _, err := t.Exec("DELETE FROM docs"); err != nil {
				return err
			}
		}
		for p, raw := range docs {
			m, err := decode(raw)
			if err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			if err := put(t, Clean(p), m); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// ---------- usuários e sessões ----------

const iters = 150000

func hashPass(pw string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	h, err := pbkdf2.Key(sha256.New, pw, salt, iters, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2$%s$%s", hex.EncodeToString(salt), hex.EncodeToString(h)), nil
}

func checkPass(stored, pw string) bool {
	p := strings.Split(stored, "$")
	if len(p) != 3 || p[0] != "pbkdf2" {
		return false
	}
	salt, err1 := hex.DecodeString(p[1])
	want, err2 := hex.DecodeString(p[2])
	if err1 != nil || err2 != nil {
		return false
	}
	h, err := pbkdf2.Key(sha256.New, pw, salt, iters, 32)
	return err == nil && subtle.ConstantTimeCompare(h, want) == 1
}

func (s *Store) CountUsers() (int, error) {
	r, err := s.db.Query("SELECT COUNT(*) FROM users")
	if err != nil {
		return 0, err
	}
	return int(r[0][0].(int64)), nil
}

// AddUser cria usuário; id vazio usa o próprio login.
func (s *Store) AddUser(id, login, name, pw string, owner bool) error {
	login = strings.TrimSpace(login)
	if login == "" || len(pw) < 6 {
		return errors.New("login obrigatório e senha com no mínimo 6 caracteres")
	}
	if id == "" {
		id = strings.ToLower(login)
	}
	if name == "" {
		name = login
	}
	h, err := hashPass(pw)
	if err != nil {
		return err
	}
	o := 0
	if owner {
		o = 1
	}
	_, err = s.db.Exec("INSERT INTO users(id,login,name,owner,pass) VALUES(?,?,?,?,?)", id, login, name, o, h)
	return err
}

func (s *Store) SetPassword(login, pw string) error {
	if len(pw) < 6 {
		return errors.New("senha com no mínimo 6 caracteres")
	}
	h, err := hashPass(pw)
	if err != nil {
		return err
	}
	n, err := s.db.Exec("UPDATE users SET pass=? WHERE login=?", h, login)
	if err == nil && n == 0 {
		err = errors.New("usuário não encontrado")
	}
	return err
}

func (s *Store) SetActive(login string, on bool) error {
	v := 0
	if on {
		v = 1
	}
	n, err := s.db.Exec("UPDATE users SET active=? WHERE login=?", v, login)
	if err == nil && n == 0 {
		err = errors.New("usuário não encontrado")
	}
	return err
}

func rowUser(r []any) User {
	return User{ID: r[0].(string), Login: r[1].(string), Name: r[2].(string), Owner: r[3].(int64) == 1}
}

func (s *Store) Users() ([]User, error) {
	r, err := s.db.Query("SELECT id,login,name,owner FROM users WHERE active=1 ORDER BY name")
	if err != nil {
		return nil, err
	}
	out := make([]User, len(r))
	for i, x := range r {
		out[i] = rowUser(x)
	}
	return out, nil
}

// Authenticate confere login/senha de usuário ativo.
func (s *Store) Authenticate(login, pw string) (*User, error) {
	r, err := s.db.Query("SELECT id,login,name,owner,pass FROM users WHERE login=? AND active=1", strings.TrimSpace(login))
	if err != nil {
		return nil, err
	}
	if len(r) == 0 {
		hashPass(pw) // equaliza o tempo de resposta
		return nil, nil
	}
	if !checkPass(r[0][4].(string), pw) {
		return nil, nil
	}
	u := rowUser(r[0])
	return &u, nil
}

func (s *Store) NewSession(uid string, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	rand.Read(b)
	sid := hex.EncodeToString(b)
	_, err := s.db.Exec("INSERT INTO sessions(sid,uid,expires) VALUES(?,?,?)", sid, uid, time.Now().Add(ttl).Unix())
	s.db.Exec("DELETE FROM sessions WHERE expires<?", time.Now().Unix())
	return sid, err
}

func (s *Store) SessionUser(sid string) (*User, error) {
	r, err := s.db.Query(`SELECT u.id,u.login,u.name,u.owner FROM sessions s JOIN users u ON u.id=s.uid
		WHERE s.sid=? AND s.expires>? AND u.active=1`, sid, time.Now().Unix())
	if err != nil || len(r) == 0 {
		return nil, err
	}
	u := rowUser(r[0])
	return &u, nil
}

func (s *Store) EndSession(sid string) { s.db.Exec("DELETE FROM sessions WHERE sid=?", sid) }

// EnsureLocalUser garante o usuário único do modo desktop (dono, sem login interativo).
func (s *Store) EnsureLocalUser() (*User, error) {
	if n, err := s.CountUsers(); err != nil {
		return nil, err
	} else if n == 0 {
		b := make([]byte, 16)
		rand.Read(b)
		if err := s.AddUser("local", "local", "Usuário local", hex.EncodeToString(b), true); err != nil {
			return nil, err
		}
	}
	us, err := s.Users()
	if err != nil {
		return nil, err
	}
	for i := range us {
		if us[i].Owner {
			return &us[i], nil
		}
	}
	return nil, errors.New("nenhum usuário dono encontrado no banco")
}
