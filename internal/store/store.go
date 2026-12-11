package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var ErrNotFound = errors.New("product not found")

type Product struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents"`
	Stock       int64  `json:"stock"`
}

type Stats struct {
	JournalMode  string `json:"journal_mode"`
	Synchronous  string `json:"synchronous"`
	PageSize     int64  `json:"page_size"`
	PageCount    int64  `json:"page_count"`
	Rows         int64  `json:"rows"`
	DBFileBytes  int64  `json:"db_file_bytes"`
	WALFileBytes int64  `json:"wal_file_bytes"`
}

type Store struct {
	db   *sql.DB
	path string
}

func Open(path, journalMode string, maxConns int) (*Store, error) {
	dsn := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(%s)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate",
		path, journalMode,
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)

	s := &Store{db: db, path: path}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS products (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT NOT NULL,
		price_cents INTEGER NOT NULL,
		stock INTEGER NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}

	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		db.Close()
		return nil, err
	}
	if !strings.EqualFold(mode, journalMode) {
		db.Close()
		return nil, fmt.Errorf("journal_mode: want %s, got %s", journalMode, mode)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Create(ctx context.Context, p Product) (Product, error) {
	err := s.db.QueryRowContext(ctx,
		"INSERT INTO products (name, description, price_cents, stock) VALUES (?, ?, ?, ?) RETURNING id",
		p.Name, p.Description, p.PriceCents, p.Stock,
	).Scan(&p.ID)
	return p, err
}

func (s *Store) Get(ctx context.Context, id int64) (Product, error) {
	p := Product{ID: id}
	err := s.db.QueryRowContext(ctx,
		"SELECT name, description, price_cents, stock FROM products WHERE id = ?", id,
	).Scan(&p.Name, &p.Description, &p.PriceCents, &p.Stock)
	if errors.Is(err, sql.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	return p, err
}

func (s *Store) List(ctx context.Context, afterID int64, limit int) ([]Product, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name, description, price_cents, stock FROM products WHERE id > ? ORDER BY id LIMIT ?",
		afterID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := []Product{}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.PriceCents, &p.Stock); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

func (s *Store) Update(ctx context.Context, p Product) error {
	res, err := s.db.ExecContext(ctx,
		"UPDATE products SET name = ?, description = ?, price_cents = ?, stock = ? WHERE id = ?",
		p.Name, p.Description, p.PriceCents, p.Stock, p.ID,
	)
	if err != nil {
		return err
	}
	return requireAffected(res)
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM products WHERE id = ?", id)
	if err != nil {
		return err
	}
	return requireAffected(res)
}

func requireAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	var sync int
	for _, q := range []struct {
		query string
		dest  any
	}{
		{"PRAGMA journal_mode", &st.JournalMode},
		{"PRAGMA synchronous", &sync},
		{"PRAGMA page_size", &st.PageSize},
		{"PRAGMA page_count", &st.PageCount},
		{"SELECT count(*) FROM products", &st.Rows},
	} {
		if err := s.db.QueryRowContext(ctx, q.query).Scan(q.dest); err != nil {
			return Stats{}, err
		}
	}
	st.Synchronous = synchronousName(sync)
	st.DBFileBytes = fileSize(s.path)
	st.WALFileBytes = fileSize(s.path + "-wal")
	return st, nil
}

func synchronousName(level int) string {
	switch level {
	case 0:
		return "off"
	case 1:
		return "normal"
	case 2:
		return "full"
	case 3:
		return "extra"
	default:
		return fmt.Sprint(level)
	}
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func IsBusy(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_BUSY
}
