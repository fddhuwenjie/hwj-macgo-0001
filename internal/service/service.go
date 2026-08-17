package service

import (
	"fmt"
	"time"

	"coldchain/internal/clock"
	"coldchain/internal/domain"
	"coldchain/internal/store"
)

// Service 冷链温控应用服务。
type Service struct {
	store store.Store
	clock clock.Clock
}

func NewService(s store.Store, c clock.Clock) *Service {
	return &Service{store: s, clock: c}
}

// CreateBox 创建药箱。
func (s *Service) CreateBox(id string, minTemp, maxTemp float64) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		box := &domain.Box{
			ID:      id,
			MinTemp: minTemp,
			MaxTemp: maxTemp,
			Status:  domain.BoxIdle,
		}
		return tx.CreateBox(box)
	})
}

// CreateBatch 创建药品批次。
func (s *Service) CreateBatch(id, drugName string, minTemp, maxTemp float64) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		batch := &domain.Batch{
			ID:       id,
			DrugName: drugName,
			MinTemp:  minTemp,
			MaxTemp:  maxTemp,
			Status:   domain.BatchFree,
		}
		return tx.CreateBatch(batch)
	})
}

// CreateTask 创建运输任务。
func (s *Service) CreateTask(id, boxID, origin, destination string, deadline time.Time) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		box, err := tx.GetBox(boxID)
		if err != nil {
			return err
		}
		if box.Status != domain.BoxIdle {
			return fmt.Errorf("药箱 %s 当前状态 %s，不可创建新任务", boxID, box.Status)
		}
		now := s.clock.Now()
		task := &domain.Task{
			ID:          id,
			BoxID:       boxID,
			Status:      domain.TaskCreated,
			Origin:      origin,
			Destination: destination,
			CreatedAt:   now,
			Deadline:    deadline,
			CurrentStop: origin,
			BatchIDs:    make([]string, 0),
		}
		return tx.CreateTask(task)
	})
}

// PackTask 装箱：将批次列表装入任务对应药箱。
func (s *Service) PackTask(taskID string, batchIDs []string) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask(taskID)
		if err != nil {
			return err
		}
		if task.Status != domain.TaskCreated {
			return domain.ErrInvalidTaskState
		}
		box, err := tx.GetBox(task.BoxID)
		if err != nil {
			return err
		}
		if box.Status != domain.BoxIdle {
			return fmt.Errorf("药箱 %s 已被占用", box.ID)
		}
		// 先校验全部批次（存在、空闲、温区匹配、无重复），全部通过后再统一写入。
		// 否则一旦中途某个批次校验失败，已写入的批次会残留在占用状态，
		// 导致任务、药箱虽回退但批次无法再用于其他任务。
		batches := make([]*domain.Batch, 0, len(batchIDs))
		seen := make(map[string]struct{}, len(batchIDs))
		for _, bid := range batchIDs {
			if _, dup := seen[bid]; dup {
				return domain.ErrBatchAlreadyAssigned
			}
			seen[bid] = struct{}{}
			batch, err := tx.GetBatch(bid)
			if err != nil {
				return err
			}
			if batch.Status != domain.BatchFree {
				return domain.ErrBatchAlreadyAssigned
			}
			if !domain.TemperatureFits(box.MinTemp, box.MaxTemp, batch.MinTemp, batch.MaxTemp) {
				return domain.ErrTemperatureMismatch
			}
			batches = append(batches, batch)
		}
		for _, batch := range batches {
			batch.Status = domain.BatchAssigned
			batch.AssignedTaskID = taskID
			if err := tx.UpdateBatch(batch); err != nil {
				return err
			}
		}
		task.BatchIDs = append(task.BatchIDs, batchIDs...)
		task.Status = domain.TaskPacked
		box.Status = domain.BoxPacking
		if err := tx.UpdateBox(box); err != nil {
			return err
		}
		return tx.UpdateTask(task)
	})
}

// StartShipment 发运任务。
func (s *Service) StartShipment(taskID string) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask(taskID)
		if err != nil {
			return err
		}
		if task.Status != domain.TaskPacked {
			return domain.ErrInvalidTaskState
		}
		box, err := tx.GetBox(task.BoxID)
		if err != nil {
			return err
		}
		if box.Status != domain.BoxPacking {
			return fmt.Errorf("药箱状态 %s 不允许发运", box.Status)
		}
		now := s.clock.Now()
		task.ShippedAt = &now
		task.Status = domain.TaskInTransit
		box.Status = domain.BoxInTransit
		if err := tx.UpdateBox(box); err != nil {
			return err
		}
		return tx.UpdateTask(task)
	})
}

// Handover 执行分段交接。
func (s *Service) Handover(taskID, fromStop, toStop, handler string) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask(taskID)
		if err != nil {
			return err
		}
		if task.Status != domain.TaskInTransit {
			return domain.ErrInvalidTaskState
		}
		if fromStop != task.CurrentStop {
			return domain.ErrHandoverNotContinuous
		}
		now := s.clock.Now()
		if task.LastHandoverAt != nil && !now.After(*task.LastHandoverAt) {
			return domain.ErrHandoverNotContinuous
		}
		if task.ShippedAt != nil && !now.After(*task.ShippedAt) {
			return domain.ErrHandoverNotContinuous
		}
		if toStop == task.Destination {
			return fmt.Errorf("到达目的地请使用到货验收")
		}
		seq := 0
		handovers, _ := tx.ListHandoversByTask(taskID)
		if len(handovers) > 0 {
			seq = handovers[len(handovers)-1].Sequence + 1
		}
		h := &domain.Handover{
			ID:       fmt.Sprintf("%s-h%d", taskID, seq),
			TaskID:   taskID,
			FromStop: fromStop,
			ToStop:   toStop,
			Handler:  handler,
			Time:     now,
			Sequence: seq,
		}
		if err := tx.CreateHandover(h); err != nil {
			return err
		}
		task.CurrentStop = toStop
		task.LastHandoverAt = &now
		return tx.UpdateTask(task)
	})
}

// AddTemperatureReading 追加温度读数，并检查连续超限。
func (s *Service) AddTemperatureReading(taskID string, value float64) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask(taskID)
		if err != nil {
			return err
		}
		if task.Status != domain.TaskInTransit && task.Status != domain.TaskReview {
			return domain.ErrInvalidTaskState
		}
		box, err := tx.GetBox(task.BoxID)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		if task.LastHandoverAt != nil && !now.After(*task.LastHandoverAt) {
			return domain.ErrHandoverNotContinuous
		}
		if task.ShippedAt != nil && !now.After(*task.ShippedAt) {
			return domain.ErrHandoverNotContinuous
		}
		r := &domain.TemperatureReading{
			ID:     fmt.Sprintf("%s-r%d", taskID, len(mustReadings(tx, taskID))),
			TaskID: taskID,
			Time:   now,
			Value:  value,
		}
		if err := tx.CreateReading(r); err != nil {
			return err
		}
		breached, _ := domain.IsTemperatureBreach(value, box.MinTemp, box.MaxTemp)
		if breached {
			task.ConsecutiveViolations++
			if task.ConsecutiveViolations >= domain.MaxConsecutiveViolations {
				task.Status = domain.TaskReview
				box.Status = domain.BoxReview
				if err := tx.UpdateBox(box); err != nil {
					return err
				}
			}
		} else {
			task.ConsecutiveViolations = 0
			if task.Status == domain.TaskReview {
				// 如果读数正常，但任务仍为 Review，这里不自动恢复，需人工 Resume。
				// 仅重置计数，状态保持不变。
			}
		}
		return tx.UpdateTask(task)
	})
}

// AcceptArrival 到货验收。
func (s *Service) AcceptArrival(taskID, handler string) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask(taskID)
		if err != nil {
			return err
		}
		if task.Status == domain.TaskReview {
			return domain.ErrReviewRequired
		}
		if task.Status != domain.TaskInTransit {
			return domain.ErrInvalidTaskState
		}
		box, err := tx.GetBox(task.BoxID)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		if task.LastHandoverAt != nil && !now.After(*task.LastHandoverAt) {
			return domain.ErrHandoverNotContinuous
		}
		// 创建最终交接（到目的地）
		seq := 0
		handovers, _ := tx.ListHandoversByTask(taskID)
		if len(handovers) > 0 {
			seq = handovers[len(handovers)-1].Sequence + 1
		}
		h := &domain.Handover{
			ID:       fmt.Sprintf("%s-h%d", taskID, seq),
			TaskID:   taskID,
			FromStop: task.CurrentStop,
			ToStop:   task.Destination,
			Handler:  handler,
			Time:     now,
			Sequence: seq,
		}
		if err := tx.CreateHandover(h); err != nil {
			return err
		}
		task.CurrentStop = task.Destination
		task.LastHandoverAt = &now
		task.ArrivedAt = &now
		task.Status = domain.TaskCompleted
		box.Status = domain.BoxCompleted
		// 释放批次占用
		for _, bid := range task.BatchIDs {
			batch, err := tx.GetBatch(bid)
			if err != nil {
				return err
			}
			batch.Status = domain.BatchFree
			batch.AssignedTaskID = ""
			if err := tx.UpdateBatch(batch); err != nil {
				return err
			}
		}
		if err := tx.UpdateBox(box); err != nil {
			return err
		}
		return tx.UpdateTask(task)
	})
}

// CancelShipment 取消发运，原子释放全部批次占用。
func (s *Service) CancelShipment(taskID string) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask(taskID)
		if err != nil {
			return err
		}
		if task.Status != domain.TaskPacked && task.Status != domain.TaskInTransit && task.Status != domain.TaskReview {
			return domain.ErrInvalidTaskState
		}
		box, err := tx.GetBox(task.BoxID)
		if err != nil {
			return err
		}
		// 释放所有批次
		for _, bid := range task.BatchIDs {
			batch, err := tx.GetBatch(bid)
			if err != nil {
				return err
			}
			batch.Status = domain.BatchFree
			batch.AssignedTaskID = ""
			if err := tx.UpdateBatch(batch); err != nil {
				return err
			}
		}
		task.Status = domain.TaskCancelled
		box.Status = domain.BoxIdle
		if err := tx.UpdateBox(box); err != nil {
			return err
		}
		return tx.UpdateTask(task)
	})
}

// ResumeFromReview 人工复核后恢复任务为在途（清除连续超限计数）。
func (s *Service) ResumeFromReview(taskID string) error {
	return s.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask(taskID)
		if err != nil {
			return err
		}
		if task.Status != domain.TaskReview {
			return domain.ErrInvalidTaskState
		}
		box, err := tx.GetBox(task.BoxID)
		if err != nil {
			return err
		}
		task.Status = domain.TaskInTransit
		task.ConsecutiveViolations = 0
		box.Status = domain.BoxInTransit
		if err := tx.UpdateBox(box); err != nil {
			return err
		}
		return tx.UpdateTask(task)
	})
}

// QueryRiskTasks 查询当前存在温控风险的任务。
func (s *Service) QueryRiskTasks() ([]domain.RiskSummary, error) {
	var summaries []domain.RiskSummary
	err := s.store.Atomic(func(tx store.TxStore) error {
		tasks, err := tx.ListTasks()
		if err != nil {
			return err
		}
		boxes := make(map[string]*domain.Box)
		readingsMap := make(map[string][]*domain.TemperatureReading)
		for _, task := range tasks {
			box, err := tx.GetBox(task.BoxID)
			if err != nil {
				return err
			}
			boxes[box.ID] = box
			list, err := tx.ListReadingsByTask(task.ID)
			if err != nil {
				return err
			}
			readingsMap[task.ID] = list
		}
		now := s.clock.Now()
		summaries = domain.ComputeRiskSummaries(tasks, boxes, readingsMap, now)
		return nil
	})
	return summaries, err
}

func mustReadings(tx store.TxStore, taskID string) []*domain.TemperatureReading {
	list, _ := tx.ListReadingsByTask(taskID)
	return list
}
