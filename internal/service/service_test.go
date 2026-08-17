package service

import (
	"testing"
	"time"

	"coldchain/internal/clock"
	"coldchain/internal/domain"
	"coldchain/internal/store"
)

func setupService(t *testing.T, start time.Time) (*Service, *clock.FakeClock) {
	t.Helper()
	mem := store.NewMemoryStore()
	fc := &clock.FakeClock{T: start}
	svc := NewService(mem, fc)
	return svc, fc
}

func mustCreateBox(t *testing.T, svc *Service, id string, min, max float64) {
	t.Helper()
	if err := svc.CreateBox(id, min, max); err != nil {
		t.Fatalf("CreateBox(%s) failed: %v", id, err)
	}
}

func mustCreateBatch(t *testing.T, svc *Service, id, drug string, min, max float64) {
	t.Helper()
	if err := svc.CreateBatch(id, drug, min, max); err != nil {
		t.Fatalf("CreateBatch(%s) failed: %v", id, err)
	}
}

func mustCreateTask(t *testing.T, svc *Service, id, boxID, origin, dest string, deadline time.Time) {
	t.Helper()
	if err := svc.CreateTask(id, boxID, origin, dest, deadline); err != nil {
		t.Fatalf("CreateTask(%s) failed: %v", id, err)
	}
}

func TestFullBusinessChain(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, fc := setupService(t, start)

	// 准备
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-1", "疫苗A", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-2", "疫苗B", 3.0, 7.0)
	deadline := start.Add(48 * time.Hour)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", deadline)

	// 装箱
	if err := svc.PackTask("task-1", []string{"batch-1", "batch-2"}); err != nil {
		t.Fatalf("PackTask failed: %v", err)
	}

	// 发运
	fc.T = fc.T.Add(time.Hour)
	if err := svc.StartShipment("task-1"); err != nil {
		t.Fatalf("StartShipment failed: %v", err)
	}

	// 分段交接：北京 -> 南京
	fc.T = fc.T.Add(2 * time.Hour)
	if err := svc.Handover("task-1", "北京", "南京", "张三"); err != nil {
		t.Fatalf("Handover failed: %v", err)
	}

	// 追加正常温度读数
	fc.T = fc.T.Add(30 * time.Minute)
	if err := svc.AddTemperatureReading("task-1", 5.0); err != nil {
		t.Fatalf("AddTemperatureReading failed: %v", err)
	}

	// 再次交接：南京 -> 上海（到达前最后一站？这里直接到达目的地？测试用 Handover 到目的地应该失败）
	fc.T = fc.T.Add(1 * time.Hour)
	err := svc.Handover("task-1", "南京", "上海", "张三")
	if err == nil {
		t.Fatal("Handover to destination should be rejected, use AcceptArrival")
	}

	// 到货验收
	fc.T = fc.T.Add(1 * time.Hour)
	if err := svc.AcceptArrival("task-1", "李四"); err != nil {
		t.Fatalf("AcceptArrival failed: %v", err)
	}

	// 验证任务完成
	var task *domain.Task
	svc.store.Atomic(func(tx store.TxStore) error {
		task, _ = tx.GetTask("task-1")
		return nil
	})
	if task.Status != domain.TaskCompleted {
		t.Fatalf("expected task completed, got %s", task.Status)
	}

	// 验证批次释放
	var b1, b2 *domain.Batch
	svc.store.Atomic(func(tx store.TxStore) error {
		b1, _ = tx.GetBatch("batch-1")
		b2, _ = tx.GetBatch("batch-2")
		return nil
	})
	if b1.Status != domain.BatchFree || b1.AssignedTaskID != "" {
		t.Fatalf("batch-1 not released")
	}
	if b2.Status != domain.BatchFree || b2.AssignedTaskID != "" {
		t.Fatalf("batch-2 not released")
	}
}

func TestTemperatureMismatchOnPack(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _ := setupService(t, start)
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-hot", "热敏药", 10.0, 15.0)
	deadline := start.Add(24 * time.Hour)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", deadline)

	if err := svc.PackTask("task-1", []string{"batch-hot"}); err != domain.ErrTemperatureMismatch {
		t.Fatalf("expected temperature mismatch, got %v", err)
	}

	// 任务状态应保持不变
	var task *domain.Task
	svc.store.Atomic(func(tx store.TxStore) error {
		task, _ = tx.GetTask("task-1")
		return nil
	})
	if task.Status != domain.TaskCreated {
		t.Fatalf("task status should remain CREATED, got %s", task.Status)
	}
}

func TestPackTaskTemperatureMismatchLeavesAllStateUnchanged(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _ := setupService(t, start)
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-fit", "疫苗A", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-hot", "高温药品", 10.0, 15.0)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", start.Add(24*time.Hour))

	err := svc.PackTask("task-1", []string{"batch-fit", "batch-hot"})
	if err != domain.ErrTemperatureMismatch {
		t.Fatalf("expected temperature mismatch, got %v", err)
	}

	err = svc.store.Atomic(func(tx store.TxStore) error {
		task, err := tx.GetTask("task-1")
		if err != nil {
			return err
		}
		box, err := tx.GetBox("box-1")
		if err != nil {
			return err
		}
		fit, err := tx.GetBatch("batch-fit")
		if err != nil {
			return err
		}
		hot, err := tx.GetBatch("batch-hot")
		if err != nil {
			return err
		}

		if task.Status != domain.TaskCreated || len(task.BatchIDs) != 0 {
			t.Fatalf("task changed after rejected pack: status=%s batches=%v", task.Status, task.BatchIDs)
		}
		if box.Status != domain.BoxIdle {
			t.Fatalf("box changed after rejected pack: status=%s", box.Status)
		}
		for _, batch := range []*domain.Batch{fit, hot} {
			if batch.Status != domain.BatchFree || batch.AssignedTaskID != "" {
				t.Fatalf("batch %s changed after rejected pack: status=%s task=%q", batch.ID, batch.Status, batch.AssignedTaskID)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("inspect state: %v", err)
	}
}

// TestPackFailureFreesBatchForOtherTask 复现用户报告的问题：
// 同一任务装入两个批次，前一批次温区符合、后一批次不匹配导致装箱失败后，
// 前一批次必须保持空闲，并能被装入另一个任务。
func TestPackFailureFreesBatchForOtherTask(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _ := setupService(t, start)
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBox(t, svc, "box-2", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-fit", "疫苗A", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-hot", "高温药品", 10.0, 15.0)
	deadline := start.Add(24 * time.Hour)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", deadline)
	mustCreateTask(t, svc, "task-2", "box-2", "北京", "广州", deadline)

	// task-1 装箱：batch-fit 温区符合，batch-hot 不匹配，整体应失败。
	if err := svc.PackTask("task-1", []string{"batch-fit", "batch-hot"}); err != domain.ErrTemperatureMismatch {
		t.Fatalf("expected temperature mismatch, got %v", err)
	}

	// batch-fit 仍应空闲，并能被另一个任务正常装箱使用。
	if err := svc.PackTask("task-2", []string{"batch-fit"}); err != nil {
		t.Fatalf("batch-fit should be reusable after a failed pack, got: %v", err)
	}
}

func TestBatchCannotBeAssignedTwice(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _ := setupService(t, start)
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBox(t, svc, "box-2", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-1", "疫苗A", 2.0, 8.0)
	deadline := start.Add(24 * time.Hour)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", deadline)
	mustCreateTask(t, svc, "task-2", "box-2", "北京", "广州", deadline)

	if err := svc.PackTask("task-1", []string{"batch-1"}); err != nil {
		t.Fatalf("PackTask task-1 failed: %v", err)
	}
	if err := svc.PackTask("task-2", []string{"batch-1"}); err != domain.ErrBatchAlreadyAssigned {
		t.Fatalf("expected batch already assigned error, got %v", err)
	}
}

func TestConsecutiveViolationsTriggerReviewAndBlockAccept(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, fc := setupService(t, start)
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-1", "疫苗A", 2.0, 8.0)
	deadline := start.Add(24 * time.Hour)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", deadline)
	if err := svc.PackTask("task-1", []string{"batch-1"}); err != nil {
		t.Fatal(err)
	}
	fc.T = fc.T.Add(time.Hour)
	if err := svc.StartShipment("task-1"); err != nil {
		t.Fatal(err)
	}

	// 添加三个连续超限读数
	for i := 0; i < domain.MaxConsecutiveViolations; i++ {
		fc.T = fc.T.Add(10 * time.Minute)
		if err := svc.AddTemperatureReading("task-1", 15.0); err != nil {
			t.Fatalf("AddTemperatureReading %d failed: %v", i, err)
		}
	}

	// 检查任务状态
	var task *domain.Task
	svc.store.Atomic(func(tx store.TxStore) error {
		task, _ = tx.GetTask("task-1")
		return nil
	})
	if task.Status != domain.TaskReview {
		t.Fatalf("expected task REVIEW, got %s", task.Status)
	}

	// 尝试验收应失败
	fc.T = fc.T.Add(time.Hour)
	if err := svc.AcceptArrival("task-1", "李四"); err != domain.ErrReviewRequired {
		t.Fatalf("expected review required error, got %v", err)
	}

	// 恢复后可以验收
	if err := svc.ResumeFromReview("task-1"); err != nil {
		t.Fatalf("ResumeFromReview failed: %v", err)
	}
	fc.T = fc.T.Add(time.Hour)
	if err := svc.AcceptArrival("task-1", "李四"); err != nil {
		t.Fatalf("AcceptArrival after resume failed: %v", err)
	}
}

func TestCancelShipmentReleasesBatches(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _ := setupService(t, start)
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-1", "疫苗A", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-2", "疫苗B", 3.0, 7.0)
	deadline := start.Add(24 * time.Hour)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", deadline)
	if err := svc.PackTask("task-1", []string{"batch-1", "batch-2"}); err != nil {
		t.Fatal(err)
	}

	if err := svc.CancelShipment("task-1"); err != nil {
		t.Fatalf("CancelShipment failed: %v", err)
	}

	// 批次应释放
	for _, bid := range []string{"batch-1", "batch-2"} {
		var batch *domain.Batch
		svc.store.Atomic(func(tx store.TxStore) error {
			batch, _ = tx.GetBatch(bid)
			return nil
		})
		if batch.Status != domain.BatchFree || batch.AssignedTaskID != "" {
			t.Fatalf("batch %s not released after cancel", bid)
		}
	}
	// 药箱应空闲
	var box *domain.Box
	svc.store.Atomic(func(tx store.TxStore) error {
		box, _ = tx.GetBox("box-1")
		return nil
	})
	if box.Status != domain.BoxIdle {
		t.Fatalf("box should be idle after cancel, got %s", box.Status)
	}
}

func TestRiskSummarySorting(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, fc := setupService(t, start)

	// 创建两个任务，药箱温区、超限幅度和期限均不同。
	mustCreateBox(t, svc, "box-1", 2.0, 8.0)
	mustCreateBox(t, svc, "box-2", -20.0, -10.0)
	mustCreateBatch(t, svc, "batch-1", "疫苗A", 2.0, 8.0)
	mustCreateBatch(t, svc, "batch-2", "冻干疫苗B", -18.0, -12.0)
	deadline1 := start.Add(10 * time.Hour) // 更紧迫
	deadline2 := start.Add(20 * time.Hour)
	mustCreateTask(t, svc, "task-1", "box-1", "北京", "上海", deadline1)
	mustCreateTask(t, svc, "task-2", "box-2", "北京", "广州", deadline2)
	mustPackageAndShip(t, svc, fc, "task-1", "box-1", []string{"batch-1"}, start)
	mustPackageAndShip(t, svc, fc, "task-2", "box-2", []string{"batch-2"}, start)

	// 任务1 超限 5 度，任务2 按其冷冻药箱温区计算超限 11 度。
	fc.T = fc.T.Add(time.Hour)
	if err := svc.AddTemperatureReading("task-1", 13.0); err != nil { // 超限5
		t.Fatal(err)
	}
	fc.T = fc.T.Add(time.Hour)
	if err := svc.AddTemperatureReading("task-2", 1.0); err != nil { // 超限11
		t.Fatal(err)
	}

	risks, err := svc.QueryRiskTasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(risks) != 2 {
		t.Fatalf("expected 2 risk summaries, got %d", len(risks))
	}
	// task-2 超限幅度更大，应排第一
	if risks[0].TaskID != "task-2" {
		t.Fatalf("expected task-2 first, got %s", risks[0].TaskID)
	}
	if risks[0].MaxBreachMagnitude != 11 || risks[1].MaxBreachMagnitude != 5 {
		t.Fatalf("unexpected breach magnitudes: %.1f, %.1f", risks[0].MaxBreachMagnitude, risks[1].MaxBreachMagnitude)
	}
}

func mustPackageAndShip(t *testing.T, svc *Service, fc *clock.FakeClock, taskID, boxID string, batchIDs []string, start time.Time) {
	t.Helper()
	if err := svc.PackTask(taskID, batchIDs); err != nil {
		t.Fatalf("PackTask(%s) failed: %v", taskID, err)
	}
	fc.T = fc.T.Add(time.Hour)
	if err := svc.StartShipment(taskID); err != nil {
		t.Fatalf("StartShipment(%s) failed: %v", taskID, err)
	}
}
