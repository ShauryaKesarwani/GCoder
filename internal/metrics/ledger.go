package metrics

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

type Ledger struct {
	dir                   string
	spent, limit, pending int64
}

func Open(dir string, limit int64) (*Ledger, error) {
	if limit <= 0 || limit > 5*Dollar {
		return nil, errors.New("budget must be positive and at most $5")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.Mkdir(filepath.Join(dir, "lock"), 0700); err != nil {
		return nil, fmt.Errorf("budget lock unavailable: %w", err)
	}
	l := &Ledger{dir: dir, limit: limit}
	b, err := os.ReadFile(filepath.Join(dir, "spent"))
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err == nil {
		l.spent, err = strconv.ParseInt(string(b), 10, 64)
	}
	if err != nil || l.spent < 0 || l.spent > 5*Dollar {
		l.Close()
		return nil, errors.New("invalid budget ledger")
	}
	return l, nil
}

func (l *Ledger) Close() error { return os.Remove(filepath.Join(l.dir, "lock")) }

func (l *Ledger) save(n int64) error {
	f, err := os.CreateTemp(l.dir, "reserve-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = fmt.Fprint(f, n)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(f.Name(), filepath.Join(l.dir, "spent")); err != nil {
		return err
	}
	l.spent = n
	return nil
}

// Reserve the full model context at the miss price, independent of our local
// context estimate. On transport failure the reservation stays on disk.
func (l *Ledger) Reserve(maxTokens int) (int64, error) {
	if l.pending != 0 || maxTokens < 1 || maxTokens > 384000 {
		return 0, errors.New("invalid or unsettled reservation")
	}
	cost := int64(Context*MissPrice) + int64(maxTokens)*OutputPrice
	return l.ReserveCost(cost)
}

// ReserveCost also covers fixed-price requests such as standalone search.
func (l *Ledger) ReserveCost(cost int64) (int64, error) {
	if l.pending != 0 || cost <= 0 || cost > l.limit {
		return 0, errors.New("invalid or unsettled reservation")
	}
	if l.spent+cost > l.limit*96/100 {
		return 0, errors.New("budget ceiling: cannot reserve next request")
	}
	if err := l.save(l.spent + cost); err != nil {
		return 0, err
	}
	l.pending = cost
	return cost, nil
}

func (l *Ledger) Settle(cost int64) error {
	if l.pending == 0 || cost < 0 {
		return errors.New("invalid settlement")
	}
	if err := l.save(l.spent - l.pending + cost); err != nil {
		return err
	}
	if cost > l.pending {
		return errors.New("usage exceeded reservation")
	}
	l.pending = 0
	return nil
}

func (l *Ledger) Percent() int64 { return l.spent * 100 / l.limit }
