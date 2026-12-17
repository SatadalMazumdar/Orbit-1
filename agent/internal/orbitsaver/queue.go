// SPDX-License-Identifier: GPL-3.0-or-later

package orbitsaver

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Kinds of deferred work.
const (
	// KindMeeting is a meeting recorded while the mode was on: only its sound was kept. Key is its folder; when the
	// mode is off it is read from its sound into transcript.md, then the notes are written (with its screenshots).
	KindMeeting = "meeting"
)

// Job is one piece of work waiting for the mode to end.
type Job struct {
	Kind  string    `json:"kind"`
	Key   string    `json:"key"`             // what it is about (a meeting's folder)
	Title string    `json:"title,omitempty"` // shown in Settings ("Meeting 14:02")
	At    time.Time `json:"at"`              // when it was queued
	Tries int       `json:"tries,omitempty"` // times it was handed out and not done (a failing job is dropped after MaxTries)
}

// MaxTries: a job handed out this many times without being done is dropped (its recording stays where it is; Read
// again from the Meetings page still works).
const MaxTries = 3

// Queue is the deferral queue, persisted as JSON at Path so it survives restarts; the zero Path keeps it in memory.
type Queue struct {
	Path string
	mu   sync.Mutex
	jobs []Job
	read bool
}

// DefaultQueuePath is orbit-saver-queue.json in dir (the data folder).
func DefaultQueuePath(dir string) string { return filepath.Join(dir, "orbit-saver-queue.json") }

func (q *Queue) load() {
	if q.read {
		return
	}
	q.read = true
	if q.Path == "" {
		return
	}
	b, err := os.ReadFile(q.Path)
	if err != nil {
		return
	}
	var jobs []Job
	if json.Unmarshal(b, &jobs) == nil {
		q.jobs = slices.DeleteFunc(jobs, func(j Job) bool { return j.Kind == "" || j.Key == "" })
	}
}

func (q *Queue) save() error {
	if q.Path == "" {
		return nil
	}
	if len(q.jobs) == 0 {
		if err := os.Remove(q.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeJSON(q.Path, q.jobs)
}

// Add queues j (At set to now when zero); one with the same kind and key is queued once (the first stays).
func (q *Queue) Add(j Job, now time.Time) error {
	if j.Kind == "" || j.Key == "" {
		return errors.New("a job needs a kind and a key")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.load()
	if slices.ContainsFunc(q.jobs, func(o Job) bool { return o.Kind == j.Kind && o.Key == j.Key }) {
		return nil
	}
	if j.At.IsZero() {
		j.At = now.UTC()
	}
	q.jobs = append(q.jobs, j)
	return q.save()
}

// List returns the jobs waiting, oldest first.
func (q *Queue) List() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.load()
	return slices.Clone(q.jobs)
}

// Len is how many wait.
func (q *Queue) Len() int { return len(q.List()) }

// Take hands out the jobs waiting (oldest first) and counts a try on each; skip leaves a job waiting without a try
// (a meeting still being recorded). Each one taken must be ended with Done (done or given up) or it is handed out
// again next time, until MaxTries.
func (q *Queue) Take(skip func(Job) bool) []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.load()
	var out []Job
	keep := q.jobs[:0]
	for _, j := range q.jobs {
		if skip != nil && skip(j) {
			keep = append(keep, j)
			continue
		}
		j.Tries++
		out = append(out, j)
		if j.Tries < MaxTries {
			keep = append(keep, j)
		}
	}
	q.jobs = keep
	q.save()
	return out
}

// Done removes the job of kind and key (finished, or it can never be done).
func (q *Queue) Done(kind, key string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.load()
	n := len(q.jobs)
	q.jobs = slices.DeleteFunc(q.jobs, func(j Job) bool { return j.Kind == kind && j.Key == key })
	if len(q.jobs) == n {
		return nil
	}
	return q.save()
}
