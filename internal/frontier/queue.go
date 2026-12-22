package frontier

import (
	"container/heap"

	"github.com/lonion-1/kuvelon-vein/internal/model"
)

type pqItem struct {
	task model.Task
	seq  int64 // insertion order, FIFO tie-break within a priority
}

// PriorityQueue is a max-heap of crawl tasks: higher Priority pops first
// (API/JS/form above plain pages), equal priorities pop FIFO.
// Not safe for concurrent use; the pipeline serializes access.
type PriorityQueue struct {
	items []pqItem
	seq   int64
}

// NewPriorityQueue returns an empty queue.
func NewPriorityQueue() *PriorityQueue {
	q := &PriorityQueue{}
	heap.Init(q)
	return q
}

// PushTask enqueues a task.
func (q *PriorityQueue) PushTask(t model.Task) {
	q.seq++
	heap.Push(q, pqItem{task: t, seq: q.seq})
}

// PopTask removes and returns the highest-priority task.
func (q *PriorityQueue) PopTask() (model.Task, bool) {
	if len(q.items) == 0 {
		return model.Task{}, false
	}
	return heap.Pop(q).(pqItem).task, true
}

// Peek returns the next task without removing it.
func (q *PriorityQueue) Peek() (model.Task, bool) {
	if len(q.items) == 0 {
		return model.Task{}, false
	}
	return q.items[0].task, true
}

// heap.Interface implementation.

func (q *PriorityQueue) Len() int { return len(q.items) }

func (q *PriorityQueue) Less(i, j int) bool {
	if q.items[i].task.Priority != q.items[j].task.Priority {
		return q.items[i].task.Priority > q.items[j].task.Priority
	}
	return q.items[i].seq < q.items[j].seq
}

func (q *PriorityQueue) Swap(i, j int) { q.items[i], q.items[j] = q.items[j], q.items[i] }

func (q *PriorityQueue) Push(x any) { q.items = append(q.items, x.(pqItem)) }

func (q *PriorityQueue) Pop() any {
	old := q.items
	n := len(old)
	item := old[n-1]
	old[n-1] = pqItem{}
	q.items = old[:n-1]
	return item
}
