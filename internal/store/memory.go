package store

import (
	"sync"

	"coldchain/internal/domain"
)

// MemoryStore 线程安全的内存存储实现。
type MemoryStore struct {
	mu      sync.Mutex
	boxes   map[string]*domain.Box
	batches map[string]*domain.Batch
	tasks   map[string]*domain.Task
	handovers map[string][]*domain.Handover
	readings  map[string][]*domain.TemperatureReading
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		boxes:     make(map[string]*domain.Box),
		batches:   make(map[string]*domain.Batch),
		tasks:     make(map[string]*domain.Task),
		handovers: make(map[string][]*domain.Handover),
		readings:  make(map[string][]*domain.TemperatureReading),
	}
}

// Atomic 加锁后执行 fn，传入自身作为无锁 TxStore。
func (m *MemoryStore) Atomic(fn func(tx TxStore) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fn(m)
}

// 以下直接实现 TxStore 接口（无锁，由外层 Atomic 保证互斥）。
func (m *MemoryStore) CreateBox(box *domain.Box) error {
	if _, exists := m.boxes[box.ID]; exists {
		return domain.ErrDuplicateID
	}
	m.boxes[box.ID] = box
	return nil
}

func (m *MemoryStore) GetBox(id string) (*domain.Box, error) {
	b, ok := m.boxes[id]
	if !ok {
		return nil, domain.ErrBoxNotFound
	}
	return b, nil
}

func (m *MemoryStore) UpdateBox(box *domain.Box) error {
	if _, ok := m.boxes[box.ID]; !ok {
		return domain.ErrBoxNotFound
	}
	m.boxes[box.ID] = box
	return nil
}

func (m *MemoryStore) CreateBatch(batch *domain.Batch) error {
	if _, exists := m.batches[batch.ID]; exists {
		return domain.ErrDuplicateID
	}
	m.batches[batch.ID] = batch
	return nil
}

func (m *MemoryStore) GetBatch(id string) (*domain.Batch, error) {
	b, ok := m.batches[id]
	if !ok {
		return nil, domain.ErrBatchNotFound
	}
	return b, nil
}

func (m *MemoryStore) UpdateBatch(batch *domain.Batch) error {
	if _, ok := m.batches[batch.ID]; !ok {
		return domain.ErrBatchNotFound
	}
	m.batches[batch.ID] = batch
	return nil
}

func (m *MemoryStore) CreateTask(task *domain.Task) error {
	if _, exists := m.tasks[task.ID]; exists {
		return domain.ErrDuplicateID
	}
	m.tasks[task.ID] = task
	return nil
}

func (m *MemoryStore) GetTask(id string) (*domain.Task, error) {
	t, ok := m.tasks[id]
	if !ok {
		return nil, domain.ErrTaskNotFound
	}
	return t, nil
}

func (m *MemoryStore) UpdateTask(task *domain.Task) error {
	if _, ok := m.tasks[task.ID]; !ok {
		return domain.ErrTaskNotFound
	}
	m.tasks[task.ID] = task
	return nil
}

func (m *MemoryStore) ListTasks() ([]*domain.Task, error) {
	result := make([]*domain.Task, 0, len(m.tasks))
	for _, t := range m.tasks {
		result = append(result, t)
	}
	return result, nil
}

func (m *MemoryStore) CreateHandover(h *domain.Handover) error {
	m.handovers[h.TaskID] = append(m.handovers[h.TaskID], h)
	return nil
}

func (m *MemoryStore) ListHandoversByTask(taskID string) ([]*domain.Handover, error) {
	return m.handovers[taskID], nil
}

func (m *MemoryStore) CreateReading(r *domain.TemperatureReading) error {
	m.readings[r.TaskID] = append(m.readings[r.TaskID], r)
	return nil
}

func (m *MemoryStore) ListReadingsByTask(taskID string) ([]*domain.TemperatureReading, error) {
	return m.readings[taskID], nil
}
