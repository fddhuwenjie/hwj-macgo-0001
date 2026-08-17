package domain

import (
	"errors"
	"time"
)

// 状态枚举
type BoxStatus string

const (
	BoxIdle      BoxStatus = "IDLE"
	BoxPacking   BoxStatus = "PACKING"
	BoxInTransit BoxStatus = "IN_TRANSIT"
	BoxReview    BoxStatus = "REVIEW"
	BoxCompleted BoxStatus = "COMPLETED"
)

type TaskStatus string

const (
	TaskCreated   TaskStatus = "CREATED"
	TaskPacked    TaskStatus = "PACKED"
	TaskInTransit TaskStatus = "IN_TRANSIT"
	TaskReview    TaskStatus = "REVIEW"
	TaskCompleted TaskStatus = "COMPLETED"
	TaskCancelled TaskStatus = "CANCELLED"
)

type BatchStatus string

const (
	BatchFree    BatchStatus = "FREE"
	BatchAssigned BatchStatus = "ASSIGNED"
)

// Box 冷链药箱
type Box struct {
	ID      string
	MinTemp float64
	MaxTemp float64
	Status  BoxStatus
}

// Batch 药品批次
type Batch struct {
	ID              string
	DrugName        string
	MinTemp         float64
	MaxTemp         float64
	Status          BatchStatus
	AssignedTaskID  string // 为空表示未被占用
}

// Task 运输任务
type Task struct {
	ID                  string
	BoxID               string
	Status              TaskStatus
	Origin              string
	Destination         string
	CreatedAt           time.Time
	ShippedAt           *time.Time
	ArrivedAt           *time.Time
	Deadline            time.Time
	CurrentStop         string
	LastHandoverAt      *time.Time
	ConsecutiveViolations int
	BatchIDs            []string
}

// Handover 交接记录
type Handover struct {
	ID       string
	TaskID   string
	FromStop string
	ToStop   string
	Handler  string
	Time     time.Time
	Sequence int
}

// TemperatureReading 温度读数
type TemperatureReading struct {
	ID     string
	TaskID string
	Time   time.Time
	Value  float64
}

// 领域错误
var (
	ErrBoxNotFound           = errors.New("药箱不存在")
	ErrBatchNotFound         = errors.New("药品批次不存在")
	ErrTaskNotFound          = errors.New("运输任务不存在")
	ErrTemperatureMismatch   = errors.New("药品温区与药箱能力不匹配")
	ErrBatchAlreadyAssigned  = errors.New("药品批次已被其他进行中任务占用")
	ErrInvalidTaskState      = errors.New("任务状态不允许当前操作")
	ErrHandoverNotContinuous = errors.New("交接双方或时间与上一段不连续")
	ErrReviewRequired        = errors.New("药箱因连续超限待复核，禁止直接验收")
	ErrDuplicateID           = errors.New("ID 已存在")
)

// 连续超限阈值
const MaxConsecutiveViolations = 3
