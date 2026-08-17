# 冷链药箱交接温控服务

本服务用于管理冷链药箱、药品批次、运输任务、交接记录和温度读数，支持装箱、发运、分段交接、追加温度读数、到货验收以及查询温控风险任务。

## 功能特性

- 药品温区与药箱能力严格匹配
- 同一药品批次不能同时装入两个进行中任务
- 交接双方和时间必须与上一段连续
- 任一读数连续超限达到规定次数后整箱进入待复核，禁止直接验收
- 取消发运原子释放全部批次占用
- 风险摘要按超限幅度、持续时长和到货期限稳定排序
- 线程安全内存存储，可注入时钟，标准库 HTTP JSON API

## 目录结构

```
.
├── cmd/server/main.go          # 服务入口
├── internal/clock              # 可注入时钟
├── internal/domain             # 领域模型与规则
├── internal/store              # 存储接口与内存实现
├── internal/service            # 应用服务层
├── internal/httpapi            # HTTP API 层
└── go.mod
```

## 运行

```bash
go run ./cmd/server
```

默认监听 `:8080`。

## API 示例

### 创建药箱
```
POST /api/boxes
{"id":"box-1","min_temp":2.0,"max_temp":8.0}
```

### 创建药品批次
```
POST /api/batches
{"id":"batch-1","drug_name":"疫苗A","min_temp":2.0,"max_temp":8.0}
```

### 创建运输任务
```
POST /api/tasks
{"id":"task-1","box_id":"box-1","origin":"北京","destination":"上海","deadline":"2025-01-01T00:00:00Z"}
```

### 装箱
```
POST /api/tasks/task-1/pack
{"batch_ids":["batch-1"]}
```

### 发运
```
POST /api/tasks/task-1/ship
```

### 交接
```
POST /api/tasks/task-1/handover
{"from_stop":"北京","to_stop":"南京","handler":"张三"}
```

### 追加温度读数
```
POST /api/tasks/task-1/readings
{"value":7.5}
```

### 到货验收
```
POST /api/tasks/task-1/accept
{"handler":"李四"}
```

### 取消发运
```
POST /api/tasks/task-1/cancel
```

### 查询风险任务
```
GET /api/risks
```

## 测试

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```
