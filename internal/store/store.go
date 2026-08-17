package store

import "coldchain/internal/domain"

// TxStore 无锁的事务内存储接口，只能在 Store.Atomic 回调中使用。
type TxStore interface {
	CreateBox(box *domain.Box) error
	GetBox(id string) (*domain.Box, error)
	UpdateBox(box *domain.Box) error

	CreateBatch(batch *domain.Batch) error
	GetBatch(id string) (*domain.Batch, error)
	UpdateBatch(batch *domain.Batch) error

	CreateTask(task *domain.Task) error
	GetTask(id string) (*domain.Task, error)
	UpdateTask(task *domain.Task) error
	ListTasks() ([]*domain.Task, error)

	CreateHandover(h *domain.Handover) error
	ListHandoversByTask(taskID string) ([]*domain.Handover, error)

	CreateReading(r *domain.TemperatureReading) error
	ListReadingsByTask(taskID string) ([]*domain.TemperatureReading, error)
}

// Store 线程安全存储接口，所有方法通过 Atomic 实现。
type Store interface {
	// Atomic 在锁内执行 fn，fn 收到的 tx 是无需加锁的视图。
	Atomic(fn func(tx TxStore) error) error

	CreateBox(box *domain.Box) error
	GetBox(id string) (*domain.Box, error)
	UpdateBox(box *domain.Box) error

	CreateBatch(batch *domain.Batch) error
	GetBatch(id string) (*domain.Batch, error)
	UpdateBatch(batch *domain.Batch) error

	CreateTask(task *domain.Task) error
	GetTask(id string) (*domain.Task, error)
	UpdateTask(task *domain.Task) error
	ListTasks() ([]*domain.Task, error)

	CreateHandover(h *domain.Handover) error
	ListHandoversByTask(taskID string) ([]*domain.Handover, error)

	CreateReading(r *domain.TemperatureReading) error
	ListReadingsByTask(taskID string) ([]*domain.TemperatureReading, error)
}
