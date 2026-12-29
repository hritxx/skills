package book

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"aside/internal/core/card"
)

// Store remembers what was shown. The book is the lasting record. The database
// adds what must stay on this computer, and is rebuilt from the book if lost.
type Store struct {
	db   *sql.DB
	book string
}

const schema = `
CREATE TABLE IF NOT EXISTS cards (
	id TEXT PRIMARY KEY, topic_key TEXT NOT NULL UNIQUE, day TEXT NOT NULL, shown_at INTEGER NOT NULL,
	opened INTEGER NOT NULL DEFAULT 0, card TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS picks (day TEXT PRIMARY KEY, n INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS avoided (field TEXT PRIMARY KEY);`

func dayOf(t time.Time) string     { return t.Local().Format(time.DateOnly) }
func topicKey(topic string) string { return strings.ToLower(strings.TrimSpace(topic)) }

// Open opens the store in the given folder and takes in any card that is
// in the book but not in the database.
func Open(home string) (*Store, error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(home, "state.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	file.Close()
	settings := "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=synchronous(full)"
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path}).String()+settings)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, book: filepath.Join(home, "book")}
	if err := s.takeInBook(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) takeInBook() error {
	return s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		cards, err := ReadCards(s.book)
		if err != nil {
			return err
		}
		for _, c := range cards {
			day, err := time.ParseInLocation(time.DateOnly, c.Date, time.Local)
			if err != nil {
				day = time.Unix(0, 0)
			}
			if err := insert(tx, c, day, "OR IGNORE"); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) inTx(work func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func insert(tx *sql.Tx, c card.Card, at time.Time, or string) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT "+or+" INTO cards (id, topic_key, day, shown_at, card) VALUES (?, ?, ?, ?, ?)",
		c.ID, topicKey(c.Topic), c.Date, at.UnixNano(), string(raw))
	return err
}

// Claim uses up the card's topic and one place in the day's limit, in one step,
// then saves the card to the book. It answers false if the topic was used
// before or the day is full. Draw the line only after a true answer.
func (s *Store) Claim(c card.Card, now time.Time, limit int) (card.Card, bool, error) {
	claimed := false
	err := s.inTx(func(tx *sql.Tx) error {
		var today, same int
		if err := tx.QueryRow("SELECT count(*) FROM cards WHERE day = ?", dayOf(now)).Scan(&today); err != nil {
			return err
		}
		if err := tx.QueryRow("SELECT count(*) FROM cards WHERE topic_key = ?", topicKey(c.Topic)).Scan(&same); err != nil {
			return err
		}
		if today >= limit || same > 0 {
			return nil
		}
		c.Date, c.Opened = dayOf(now), false
		for n := 1; ; n++ {
			c.ID = slug(c)
			if n > 1 {
				c.ID = fmt.Sprintf("%s-%d", c.ID, n)
			}
			var taken int
			if err := tx.QueryRow("SELECT count(*) FROM cards WHERE id = ?", c.ID).Scan(&taken); err != nil {
				return err
			}
			if taken == 0 {
				break
			}
		}
		if err := insert(tx, c, now, ""); err != nil {
			return err
		}
		claimed = true
		// Inside the transaction, so a book that cannot be written uses up nothing.
		return writeCard(s.book, c)
	})
	if err != nil || !claimed {
		return card.Card{}, false, err
	}
	return c, true, nil
}

// IsUsed tells whether the topic was shown before.
func (s *Store) IsUsed(topic string) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT count(*) FROM cards WHERE topic_key = ?", topicKey(topic)).Scan(&n)
	return n > 0, err
}

// CountPick counts one pick call against the day, or answers false if the day
// is full.
func (s *Store) CountPick(now time.Time, limit int) (bool, error) {
	ok := false
	err := s.inTx(func(tx *sql.Tx) error {
		var n int
		err := tx.QueryRow("SELECT n FROM picks WHERE day = ?", dayOf(now)).Scan(&n)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if n >= limit {
			return nil
		}
		ok = true
		_, err = tx.Exec("INSERT INTO picks VALUES (?, 1) ON CONFLICT (day) DO UPDATE SET n = n + 1", dayOf(now))
		return err
	})
	return ok && err == nil, err
}

// Picks tells how many pick calls the day had.
func (s *Store) Picks(now time.Time) (n int, err error) {
	return n, s.db.QueryRow("SELECT coalesce(sum(n), 0) FROM picks WHERE day = ?", dayOf(now)).Scan(&n)
}

func (s *Store) cards(where string, args ...any) ([]card.Card, error) {
	rows, err := s.db.Query(`SELECT id, opened, card, (SELECT count(*) FROM cards AS b
		WHERE b.shown_at < cards.shown_at OR b.shown_at = cards.shown_at AND b.rowid <= cards.rowid)
		FROM cards `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cards []card.Card
	for rows.Next() {
		var c card.Card
		var id, raw string
		var opened bool
		var number int
		if err := rows.Scan(&id, &opened, &raw, &number); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, err
		}
		c.ID, c.Opened, c.Number, c.Colour = id, opened, number, card.ColourOf(c.Field)
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

func one(cards []card.Card, err error) (card.Card, bool, error) {
	if err != nil || len(cards) == 0 {
		return card.Card{}, false, err
	}
	return cards[0], true, nil
}

// Card finds a card by its id.
func (s *Store) Card(id string) (card.Card, bool, error) { return one(s.cards("WHERE id = ?", id)) }

// Latest finds the card shown last.
func (s *Store) Latest() (card.Card, bool, error) {
	return one(s.cards("ORDER BY shown_at DESC, rowid DESC LIMIT 1"))
}

// Today lists the day's cards, oldest first.
func (s *Store) Today(now time.Time) ([]card.Card, error) {
	return s.cards("WHERE day = ? ORDER BY shown_at, rowid", dayOf(now))
}

// Past lists the newest cards, newest first.
func (s *Store) Past(limit int) ([]card.Card, error) {
	return s.cards("ORDER BY shown_at DESC, rowid DESC LIMIT ?", limit)
}

func (s *Store) MarkOpened(id string) error {
	_, err := s.db.Exec("UPDATE cards SET opened = 1 WHERE id = ?", id)
	return err
}

// Avoid saves the card's subject area, so that later picks lean away from it.
func (s *Store) Avoid(id string) error {
	c, ok, err := s.Card(id)
	if err != nil || !ok || c.Field == "" {
		return err
	}
	_, err = s.db.Exec("INSERT OR IGNORE INTO avoided VALUES (?)", c.Field)
	return err
}

// Avoided lists the subject areas the user does not want.
func (s *Store) Avoided() ([]string, error) {
	rows, err := s.db.Query("SELECT field FROM avoided ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var fields []string
	for rows.Next() {
		var field string
		if err := rows.Scan(&field); err != nil {
			return nil, err
		}
		fields = append(fields, field)
	}
	return fields, rows.Err()
}
