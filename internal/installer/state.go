package installer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Status is where a tool is in its install
type Status string

const (
	Pending Status = "pending"
	Running Status = "running"
	Done    Status = "done"
	Skipped Status = "skipped" // it was installed already
	Failed  Status = "failed"
)

// Entry is the saved progress of one tool
type Entry struct {
	Status   Status `json:"status"`
	InDocker bool   `json:"in_docker"`
}

// Unfinished tells if the tool still needs work
func (e Entry) Unfinished() bool {
	return e.Status == Pending || e.CutOff()
}

// CutOff means the install started but did not complete
func (e Entry) CutOff() bool {
	return e.Status == Running || e.Status == Failed
}

// Store keeps progress on disk, so a stopped setup can continue later
type Store struct {
	path    string
	mu      sync.Mutex
	entries map[string]Entry
	saveErr error
}

// OpenStore reads saved progress, a missing file is an empty store
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, entries: map[string]Entry{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.entries); err != nil {
		return nil, fmt.Errorf("%s is damaged, delete it and try again: %w", path, err)
	}
	return s, nil
}

// Unfinished returns the tools left over from the last run
func (s *Store) Unfinished() map[string]Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	left := map[string]Entry{}
	for id, e := range s.entries {
		if e.Unfinished() {
			left[id] = e
		}
	}
	return left
}

// Forget drops a tool that was removed, so it is not offered again
func (s *Store) Forget(id string, inDocker bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.entries[id]; !ok || e.InDocker != inDocker {
		return nil
	}
	delete(s.entries, id)
	return s.save()
}

// SaveError is the last problem while saving progress, if any
func (s *Store) SaveError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveErr
}

// begin replaces the old selection with the new jobs
func (s *Store) begin(jobs []Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := map[string]Entry{}
	for _, job := range jobs {
		status := Pending
		// remember a cut off install, it must run again even if the binary exists
		if old := s.entries[job.ID]; old.CutOff() && old.InDocker == job.InDocker {
			status = old.Status
		}
		next[job.ID] = Entry{Status: status, InDocker: job.InDocker}
	}
	s.entries = next
	return s.save()
}

func (s *Store) wasCutOff(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entries[id].CutOff()
}

func (s *Store) set(id string, status Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[id]
	e.Status = status
	s.entries[id] = e
	if err := s.save(); err != nil {
		s.saveErr = err
	}
}

// save writes a temp file and renames it, so the file is never half written
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
