// Package store keeps the event journal in bbolt. Events are numbered from 1
// and never rewritten; retention prunes the old ones.
package store

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	bolt "go.etcd.io/bbolt"

	"status-neko/internal/model"
)

var (
	bucketEvents = []byte("events")
	bucketMeta   = []byte("meta")
	keyLastSeq   = []byte("lastSeq")
)

// Store is safe for concurrent use by the collectors.
type Store struct {
	db *bolt.DB
}

// Open opens or creates the database at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 5 * time.Second})
	if err != nil {
		return nil, err
	}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{bucketEvents, bucketMeta} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Append assigns the next sequence number to ev and stores it.
func (s *Store) Append(ev model.Event) (model.Event, error) {
	err := s.db.Update(func(tx *bolt.Tx) error {
		events := tx.Bucket(bucketEvents)
		meta := tx.Bucket(bucketMeta)
		seq := decodeSeq(meta.Get(keyLastSeq)) + 1
		ev.Seq = seq
		data, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		if err := events.Put(encodeSeq(seq), data); err != nil {
			return err
		}
		return meta.Put(keyLastSeq, encodeSeq(seq))
	})
	return ev, err
}

// LastSeq returns the newest assigned sequence number, or 0 when empty.
func (s *Store) LastSeq() (uint64, error) {
	var seq uint64
	err := s.db.View(func(tx *bolt.Tx) error {
		seq = decodeSeq(tx.Bucket(bucketMeta).Get(keyLastSeq))
		return nil
	})
	return seq, err
}

// After returns up to limit events with a sequence greater than after, oldest
// first. A non-positive limit returns every matching event.
func (s *Store) After(after uint64, limit int) ([]model.Event, error) {
	var out []model.Event
	err := s.db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket(bucketEvents).Cursor()
		for k, v := c.Seek(encodeSeq(after + 1)); k != nil; k, v = c.Next() {
			var ev model.Event
			if err := json.Unmarshal(v, &ev); err != nil {
				continue
			}
			out = append(out, ev)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
		return nil
	})
	return out, err
}

// Prune deletes events older than cutoff.
func (s *Store) Prune(cutoff time.Time) (int, error) {
	var removed int
	err := s.db.Update(func(tx *bolt.Tx) error {
		c := tx.Bucket(bucketEvents).Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var ev model.Event
			if err := json.Unmarshal(v, &ev); err != nil {
				continue
			}
			if !ev.At.Before(cutoff) {
				break
			}
			if err := c.Delete(); err != nil {
				return err
			}
			removed++
		}
		return nil
	})
	return removed, err
}

func encodeSeq(seq uint64) []byte {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], seq)
	return b[:]
}

func decodeSeq(b []byte) uint64 {
	if len(b) != 8 {
		return 0
	}
	return binary.BigEndian.Uint64(b)
}
