package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"coldchain/internal/clock"
	"coldchain/internal/service"
	"coldchain/internal/store"
)

func TestCreateBoxAPI(t *testing.T) {
	svc := service.NewService(store.NewMemoryStore(), clock.RealClock{})
	handler := NewHandler(svc)

	body := []byte(`{"id":"box-1","min_temp":2.0,"max_temp":8.0}`)
	req := httptest.NewRequest(http.MethodPost, "/api/boxes", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
}

func TestRiskQueryAPI(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	svc := service.NewService(store.NewMemoryStore(), &clock.FakeClock{T: start})
	handler := NewHandler(svc)

	// 通过 API 创建资源略繁琐，此处仅测试风险查询空结果
	req := httptest.NewRequest(http.MethodGet, "/api/risks", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var risks []map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &risks); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(risks) != 0 {
		t.Fatalf("expected empty risks, got %d", len(risks))
	}
}
