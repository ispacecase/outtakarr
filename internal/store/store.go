// Package store keeps everything in one SQLite file. Writes are flushed to disk before they return, because
// an action is only allowed to start after its intent is safely recorded.
package store

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const Schema = 1

type DB struct {
	db  *sql.DB
	Dir string
	gcm cipher.AEAD
}

var ErrNone = errors.New("not found")

func Open(dir string) (*DB, error) {
	dsn := "file::memory:?cache=shared"
	var key []byte
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		os.Chmod(dir, 0o700)
		kp := filepath.Join(dir, "secret.key")
		b, err := os.ReadFile(kp)
		if errors.Is(err, os.ErrNotExist) {
			b = make([]byte, 32)
			rand.Read(b)
			if err := os.WriteFile(kp, b, 0o600); err != nil {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		}
		key = b
		p := filepath.Join(dir, File)
		if old := filepath.Join(dir, OldFile); missing(p) && !missing(old) {
			p = old
		}
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600); err == nil {
			f.Close()
		}
		dsn = "file:" + p + "?_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(10000)"
	} else {
		key = make([]byte, 32)
		rand.Read(key)
		dsn = fmt.Sprintf("file:mem%x?mode=memory&cache=shared", key[:6])
	}
	if len(key) != 32 {
		return nil, errors.New("secret.key is damaged")
	}
	bl, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(bl)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &DB{db: db, Dir: dir, gcm: g}
	return s, s.migrate()
}

// File is the database. OldFile is what it was called when the app was called Reclaimarr.
const File, OldFile = "outtakarr.db", "reclaimarr.db"

func missing(p string) bool { _, err := os.Lstat(p); return errors.Is(err, os.ErrNotExist) }

// Rename gives a database from before the new name its new one. Nothing else may have it open. What the last run had
// not yet written into it is written in first, because that lies in a second file that goes by the old name.
func Rename(dir string) error {
	old, now := filepath.Join(dir, OldFile), filepath.Join(dir, File)
	if missing(old) || !missing(now) {
		return nil
	}
	db, err := Open(dir)
	if err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	if i, err := os.Stat(old + "-wal"); err == nil && i.Size() > 0 {
		return errors.New("the database is still in use")
	}
	os.Remove(old + "-wal")
	os.Remove(old + "-shm")
	return os.Rename(old, now)
}

func (s *DB) migrate() error {
	var v int
	if err := s.db.QueryRow("pragma user_version").Scan(&v); err != nil {
		return fmt.Errorf("the database cannot be read: %w", err)
	}
	if v > Schema {
		return errors.New("this data was made by a newer version of Outtakarr; update the program, or restore an older backup")
	}
	if v == 0 {
		_, err := s.db.Exec(`create table if not exists docs(kind text, id text, body blob, at integer, primary key(kind,id)) without rowid;
create table if not exists samples(kind text, id text, at integer, a integer, b integer, primary key(kind,id,at)) without rowid;
pragma user_version=1;`)
		return err
	}
	return nil
}

func (s *DB) Close() error { return s.db.Close() }

// Big documents are squeezed.
func pack(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil || len(b) < 4096 {
		return b, err
	}
	var z bytes.Buffer
	w, _ := gzip.NewWriterLevel(&z, gzip.BestSpeed)
	w.Write(b)
	w.Close()
	return z.Bytes(), nil
}

func unpack(b []byte, v any) error {
	if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
		r, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return err
		}
		if b, err = io.ReadAll(r); err != nil {
			return err
		}
	}
	return json.Unmarshal(b, v)
}

func (s *DB) Put(kind, id string, v any) error {
	b, err := pack(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("insert into docs(kind,id,body,at) values(?,?,?,?) on conflict(kind,id) do update set body=excluded.body, at=excluded.at", kind, id, b, time.Now().UnixMilli())
	return err
}

func (s *DB) Get(kind, id string, v any) error {
	var b []byte
	err := s.db.QueryRow("select body from docs where kind=? and id=?", kind, id).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNone
	}
	if err != nil {
		return err
	}
	return unpack(b, v)
}

// Doc is a document as it is, and when it was last written.
type Doc struct {
	At   time.Time
	Body json.RawMessage
}

func plain(b []byte) (json.RawMessage, error) { var r json.RawMessage; return r, unpack(b, &r) }

// One reads a document as it is. One that is not there has no body.
func (s *DB) One(kind, id string) (d Doc, err error) {
	var b []byte
	var at int64
	if err = s.db.QueryRow("select body, at from docs where kind=? and id=?", kind, id).Scan(&b, &at); errors.Is(err, sql.ErrNoRows) {
		return d, nil
	} else if err != nil {
		return d, err
	}
	d.At = time.UnixMilli(at).UTC()
	d.Body, err = plain(b)
	return d, err
}

// Raw reads every document of a kind as it is.
func (s *DB) Raw(kind string) (map[string]Doc, error) {
	rows, err := s.db.Query("select id, body, at from docs where kind=?", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Doc{}
	for rows.Next() {
		var id string
		var b []byte
		var at int64
		if err := rows.Scan(&id, &b, &at); err != nil {
			return nil, err
		}
		p, err := plain(b)
		if err != nil {
			return nil, err
		}
		out[id] = Doc{time.UnixMilli(at).UTC(), p}
	}
	return out, rows.Err()
}

// PutAt writes a document that was made at another moment, on another copy.
func (s *DB) PutAt(kind, id string, v any, at time.Time) error {
	if err := s.Put(kind, id, v); err != nil || at.IsZero() || at.After(time.Now()) {
		return err
	}
	_, err := s.db.Exec("update docs set at=? where kind=? and id=?", at.UnixMilli(), kind, id)
	return err
}

func (s *DB) Del(kind, id string) error {
	_, err := s.db.Exec("delete from docs where kind=? and id=?", kind, id)
	return err
}

func (s *DB) Prune(kind string, before time.Time) {
	s.db.Exec("delete from docs where kind=? and at<?", kind, before.UnixMilli())
}

// All reads every document of a kind, oldest id first.
func All[T any](s *DB, kind string) ([]T, error) {
	rows, err := s.db.Query("select body from docs where kind=? order by id", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		var v T
		if err := unpack(b, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type Sample struct {
	At time.Time `json:"at"`
	A  int64     `json:"a"`
	B  int64     `json:"b"`
}

func (s *DB) Sample(kind, id string, at time.Time, a, b int64) error {
	_, err := s.db.Exec("insert or replace into samples values(?,?,?,?,?)", kind, id, at.Unix(), a, b)
	return err
}

func (s *DB) Samples(kind, id string, since time.Time) ([]Sample, error) {
	rows, err := s.db.Query("select at,a,b from samples where kind=? and id=? and at>=? order by at", kind, id, since.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sample{}
	for rows.Next() {
		var t int64
		var x Sample
		if err := rows.Scan(&t, &x.A, &x.B); err != nil {
			return nil, err
		}
		x.At = time.Unix(t, 0).UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// Seal and Unseal protect passwords at rest. The key is a separate file only this user can read.
func (s *DB) Seal(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	b, _ := json.Marshal(m)
	n := make([]byte, s.gcm.NonceSize())
	rand.Read(n)
	return base64.StdEncoding.EncodeToString(s.gcm.Seal(n, n, b, nil))
}

func (s *DB) Unseal(t string) (map[string]string, error) {
	if t == "" {
		return map[string]string{}, nil
	}
	b, err := base64.StdEncoding.DecodeString(t)
	if err != nil || len(b) < s.gcm.NonceSize() {
		return nil, errors.New("a saved password is damaged")
	}
	b, err = s.gcm.Open(nil, b[:s.gcm.NonceSize()], b[s.gcm.NonceSize():], nil)
	if err != nil {
		return nil, errors.New("a saved password cannot be read; secret.key does not match this database")
	}
	m := map[string]string{}
	return m, json.Unmarshal(b, &m)
}

// Copy writes a consistent copy of the database to a new file.
func (s *DB) Copy(to string) error {
	if _, err := os.Stat(to); err == nil {
		return errors.New("that file already exists")
	}
	_, err := s.db.Exec("vacuum into '" + strings.ReplaceAll(to, "'", "''") + "'")
	return err
}
