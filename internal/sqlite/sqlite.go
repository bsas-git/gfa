// Package sqlite é uma camada fina sobre o driver Go puro modernc.org/sqlite
// (sem cgo: compila com CGO_ENABLED=0 e gera binário estático).
package sqlite

import (
	"context"
	"database/sql"
	"net/url"
	"sync"

	_ "modernc.org/sqlite"
)

type DB struct {
	mu sync.Mutex
	db *sql.DB
}

// Open abre (ou cria) o arquivo e aplica os pragmas padrão (WAL, busy_timeout).
func Open(path string) (*DB, error) {
	q := url.Values{}
	for _, p := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(1)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // um escritor por vez; o servidor já serializa
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return &DB{db: db}, nil
}

func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.db.Close()
}

type runner interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func exec(r runner, q string, args ...any) (int64, error) {
	res, err := r.ExecContext(context.Background(), q, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// query devolve as linhas (nil, int64, float64 ou string por coluna).
func query(r runner, q string, args ...any) ([][]any, error) {
	rows, err := r.QueryContext(context.Background(), q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out [][]any
	for rows.Next() {
		row := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range row {
			ptr[i] = &row[i]
		}
		if err := rows.Scan(ptr...); err != nil {
			return nil, err
		}
		for i, v := range row {
			if b, ok := v.([]byte); ok {
				row[i] = string(b)
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (d *DB) Exec(q string, args ...any) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return exec(d.db, q, args...)
}

func (d *DB) Query(q string, args ...any) ([][]any, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return query(d.db, q, args...)
}

// Tx executa fn dentro de uma transação (BEGIN IMMEDIATE), segurando o lock do banco.
func (d *DB) Tx(fn func(t *Tx) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	ctx := context.Background()
	c, err := d.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	if err := fn(&Tx{c}); err != nil {
		c.ExecContext(ctx, "ROLLBACK")
		return err
	}
	_, err = c.ExecContext(ctx, "COMMIT")
	return err
}

type Tx struct{ c *sql.Conn }

func (t *Tx) Exec(q string, a ...any) (int64, error)    { return exec(t.c, q, a...) }
func (t *Tx) Query(q string, a ...any) ([][]any, error) { return query(t.c, q, a...) }
