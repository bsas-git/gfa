// Package sqlite é um binding mínimo (cgo) da libsqlite3 do sistema.
// Sem dependências externas: exige gcc e libsqlite3-dev (apt install libsqlite3-dev).
package sqlite

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
static int gfa_bind_text(sqlite3_stmt *s, int i, const char *t, int n) { return sqlite3_bind_text(s, i, t, n, SQLITE_TRANSIENT); }
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

type DB struct {
	mu sync.Mutex
	p  *C.sqlite3
}

// Open abre (ou cria) o arquivo e aplica os pragmas padrão (WAL, busy_timeout).
func Open(path string) (*DB, error) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	var p *C.sqlite3
	if rc := C.sqlite3_open_v2(cp, &p, C.SQLITE_OPEN_READWRITE|C.SQLITE_OPEN_CREATE|C.SQLITE_OPEN_FULLMUTEX, nil); rc != C.SQLITE_OK {
		msg := C.GoString(C.sqlite3_errmsg(p))
		C.sqlite3_close(p)
		return nil, fmt.Errorf("sqlite: abrir %s: %s", path, msg)
	}
	d := &DB{p: p}
	for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA synchronous=NORMAL", "PRAGMA busy_timeout=5000", "PRAGMA foreign_keys=ON"} {
		if _, err := d.Query(q); err != nil {
			d.Close()
			return nil, err
		}
	}
	return d, nil
}

func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p != nil {
		C.sqlite3_close(d.p)
		d.p = nil
	}
	return nil
}

// Exec executa uma instrução sem retorno de linhas e devolve as linhas afetadas.
func (d *DB) Exec(q string, args ...any) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.exec(q, args...)
}

// Query executa e devolve as linhas (nil, int64, float64 ou string por coluna).
func (d *DB) Query(q string, args ...any) ([][]any, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.query(q, args...)
}

// Tx executa fn dentro de uma transação, segurando o lock do banco.
func (d *DB) Tx(fn func(t *Tx) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	if err := fn(&Tx{d}); err != nil {
		d.exec("ROLLBACK")
		return err
	}
	_, err := d.exec("COMMIT")
	return err
}

type Tx struct{ d *DB }

func (t *Tx) Exec(q string, a ...any) (int64, error)    { return t.d.exec(q, a...) }
func (t *Tx) Query(q string, a ...any) ([][]any, error) { return t.d.query(q, a...) }

func (d *DB) errf(op string) error {
	return fmt.Errorf("sqlite: %s: %s", op, C.GoString(C.sqlite3_errmsg(d.p)))
}

func (d *DB) prepare(q string, args []any) (*C.sqlite3_stmt, error) {
	if d.p == nil {
		return nil, errors.New("sqlite: banco fechado")
	}
	cq := C.CString(q)
	defer C.free(unsafe.Pointer(cq))
	var st *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(d.p, cq, -1, &st, nil); rc != C.SQLITE_OK {
		return nil, d.errf("preparar")
	}
	for i, a := range args {
		idx := C.int(i + 1)
		var rc C.int
		switch v := a.(type) {
		case nil:
			rc = C.sqlite3_bind_null(st, idx)
		case int:
			rc = C.sqlite3_bind_int64(st, idx, C.sqlite3_int64(v))
		case int64:
			rc = C.sqlite3_bind_int64(st, idx, C.sqlite3_int64(v))
		case bool:
			b := 0
			if v {
				b = 1
			}
			rc = C.sqlite3_bind_int64(st, idx, C.sqlite3_int64(b))
		case float64:
			rc = C.sqlite3_bind_double(st, idx, C.double(v))
		case string:
			cs := C.CString(v)
			rc = C.gfa_bind_text(st, idx, cs, C.int(len(v)))
			C.free(unsafe.Pointer(cs))
		case []byte:
			cs := C.CString(string(v))
			rc = C.gfa_bind_text(st, idx, cs, C.int(len(v)))
			C.free(unsafe.Pointer(cs))
		default:
			C.sqlite3_finalize(st)
			return nil, fmt.Errorf("sqlite: tipo de argumento não suportado: %T", a)
		}
		if rc != C.SQLITE_OK {
			e := d.errf("bind")
			C.sqlite3_finalize(st)
			return nil, e
		}
	}
	return st, nil
}

func (d *DB) exec(q string, args ...any) (int64, error) {
	st, err := d.prepare(q, args)
	if err != nil {
		return 0, err
	}
	defer C.sqlite3_finalize(st)
	for {
		switch rc := C.sqlite3_step(st); rc {
		case C.SQLITE_ROW:
			continue
		case C.SQLITE_DONE:
			return int64(C.sqlite3_changes(d.p)), nil
		default:
			return 0, d.errf("executar")
		}
	}
}

func (d *DB) query(q string, args ...any) ([][]any, error) {
	st, err := d.prepare(q, args)
	if err != nil {
		return nil, err
	}
	defer C.sqlite3_finalize(st)
	n := int(C.sqlite3_column_count(st))
	var out [][]any
	for {
		rc := C.sqlite3_step(st)
		if rc == C.SQLITE_DONE {
			return out, nil
		}
		if rc != C.SQLITE_ROW {
			return nil, d.errf("consultar")
		}
		row := make([]any, n)
		for i := 0; i < n; i++ {
			ci := C.int(i)
			switch C.sqlite3_column_type(st, ci) {
			case C.SQLITE_INTEGER:
				row[i] = int64(C.sqlite3_column_int64(st, ci))
			case C.SQLITE_FLOAT:
				row[i] = float64(C.sqlite3_column_double(st, ci))
			case C.SQLITE_NULL:
				row[i] = nil
			default:
				p := C.sqlite3_column_text(st, ci)
				l := C.sqlite3_column_bytes(st, ci)
				row[i] = C.GoStringN((*C.char)(unsafe.Pointer(p)), l)
			}
		}
		out = append(out, row)
	}
}
