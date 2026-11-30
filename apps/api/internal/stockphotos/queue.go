// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"sync"

	"github.com/google/uuid"
)

type job struct {
	DormitoryID uuid.UUID
	Key         string
}

// fairQueue is the bounded, de-duplicated queue of dish names to search. Dormitories take turns
// (round robin), so one dormitory with many new dishes cannot starve the others. When it is
// full, new names wait for the periodic scan of pending rows.
type fairQueue struct {
	mu      sync.Mutex
	byDorm  map[uuid.UUID][]string
	order   []uuid.UUID
	queued  map[job]bool
	size    int
	limit   int
	waiting chan struct{}
}

func newFairQueue(limit int) *fairQueue {
	return &fairQueue{byDorm: map[uuid.UUID][]string{}, queued: map[job]bool{}, limit: limit, waiting: make(chan struct{}, 1)}
}

// push adds a job; it reports false when the job is already queued or the queue is full.
func (q *fairQueue) push(j job) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.queued[j] || q.size >= q.limit {
		return false
	}
	if _, ok := q.byDorm[j.DormitoryID]; !ok {
		q.order = append(q.order, j.DormitoryID)
	}
	q.byDorm[j.DormitoryID] = append(q.byDorm[j.DormitoryID], j.Key)
	q.queued[j] = true
	q.size++
	select {
	case q.waiting <- struct{}{}:
	default:
	}
	return true
}

// pop takes the next job: the first name of the dormitory whose turn it is.
func (q *fairQueue) pop() (job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.order) == 0 {
		return job{}, false
	}
	d := q.order[0]
	keys := q.byDorm[d]
	j := job{DormitoryID: d, Key: keys[0]}
	q.order = q.order[1:]
	if len(keys) > 1 {
		q.byDorm[d] = keys[1:]
		q.order = append(q.order, d)
	} else {
		delete(q.byDorm, d)
	}
	delete(q.queued, j)
	q.size--
	return j, true
}
