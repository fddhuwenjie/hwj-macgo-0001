package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"coldchain/internal/service"
)

// Handler HTTP API 处理器。
type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	parts := strings.Split(path, "/")

	if len(parts) == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	switch parts[0] {
	case "boxes":
		if r.Method == http.MethodPost && len(parts) == 1 {
			h.createBox(w, r)
			return
		}
	case "batches":
		if r.Method == http.MethodPost && len(parts) == 1 {
			h.createBatch(w, r)
			return
		}
	case "tasks":
		if r.Method == http.MethodPost && len(parts) == 1 {
			h.createTask(w, r)
			return
		}
		if len(parts) == 3 && parts[1] != "" {
			taskID := parts[1]
			switch parts[2] {
			case "pack":
				if r.Method == http.MethodPost {
					h.packTask(w, r, taskID)
					return
				}
			case "ship":
				if r.Method == http.MethodPost {
					h.shipTask(w, r, taskID)
					return
				}
			case "handover":
				if r.Method == http.MethodPost {
					h.handover(w, r, taskID)
					return
				}
			case "readings":
				if r.Method == http.MethodPost {
					h.addReading(w, r, taskID)
					return
				}
			case "accept":
				if r.Method == http.MethodPost {
					h.acceptArrival(w, r, taskID)
					return
				}
			case "cancel":
				if r.Method == http.MethodPost {
					h.cancelShipment(w, r, taskID)
					return
				}
			case "resume":
				if r.Method == http.MethodPost {
					h.resumeFromReview(w, r, taskID)
					return
				}
			}
		}
	case "risks":
		if r.Method == http.MethodGet && len(parts) == 1 {
			h.queryRisks(w, r)
			return
		}
	}
	http.Error(w, "not found", http.StatusNotFound)
}

type createBoxReq struct {
	ID      string  `json:"id"`
	MinTemp float64 `json:"min_temp"`
	MaxTemp float64 `json:"max_temp"`
}

func (h *Handler) createBox(w http.ResponseWriter, r *http.Request) {
	var req createBoxReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.svc.CreateBox(req.ID, req.MinTemp, req.MaxTemp); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"status": "created", "id": req.ID})
}

type createBatchReq struct {
	ID       string  `json:"id"`
	DrugName string  `json:"drug_name"`
	MinTemp  float64 `json:"min_temp"`
	MaxTemp  float64 `json:"max_temp"`
}

func (h *Handler) createBatch(w http.ResponseWriter, r *http.Request) {
	var req createBatchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.svc.CreateBatch(req.ID, req.DrugName, req.MinTemp, req.MaxTemp); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"status": "created", "id": req.ID})
}

type createTaskReq struct {
	ID          string `json:"id"`
	BoxID       string `json:"box_id"`
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
	Deadline    string `json:"deadline"` // RFC3339
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	deadline, err := time.Parse(time.RFC3339, req.Deadline)
	if err != nil {
		http.Error(w, "invalid deadline", http.StatusBadRequest)
		return
	}
	if err := h.svc.CreateTask(req.ID, req.BoxID, req.Origin, req.Destination, deadline); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"status": "created", "id": req.ID})
}

type packTaskReq struct {
	BatchIDs []string `json:"batch_ids"`
}

func (h *Handler) packTask(w http.ResponseWriter, r *http.Request, taskID string) {
	var req packTaskReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.svc.PackTask(taskID, req.BatchIDs); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "packed", "task_id": taskID})
}

func (h *Handler) shipTask(w http.ResponseWriter, r *http.Request, taskID string) {
	if err := h.svc.StartShipment(taskID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "shipped", "task_id": taskID})
}

type handoverReq struct {
	FromStop string `json:"from_stop"`
	ToStop   string `json:"to_stop"`
	Handler  string `json:"handler"`
}

func (h *Handler) handover(w http.ResponseWriter, r *http.Request, taskID string) {
	var req handoverReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.svc.Handover(taskID, req.FromStop, req.ToStop, req.Handler); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "handover_done", "task_id": taskID})
}

type readingReq struct {
	Value float64 `json:"value"`
}

func (h *Handler) addReading(w http.ResponseWriter, r *http.Request, taskID string) {
	var req readingReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.svc.AddTemperatureReading(taskID, req.Value); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "reading_added", "task_id": taskID})
}

type acceptReq struct {
	Handler string `json:"handler"`
}

func (h *Handler) acceptArrival(w http.ResponseWriter, r *http.Request, taskID string) {
	var req acceptReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.svc.AcceptArrival(taskID, req.Handler); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "arrived", "task_id": taskID})
}

func (h *Handler) cancelShipment(w http.ResponseWriter, r *http.Request, taskID string) {
	if err := h.svc.CancelShipment(taskID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "cancelled", "task_id": taskID})
}

func (h *Handler) resumeFromReview(w http.ResponseWriter, r *http.Request, taskID string) {
	if err := h.svc.ResumeFromReview(taskID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "resumed", "task_id": taskID})
}

func (h *Handler) queryRisks(w http.ResponseWriter, r *http.Request) {
	summaries, err := h.svc.QueryRiskTasks()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(summaries)
}

func (h *Handler) formatError(err error) string {
	return fmt.Sprintf("{\"error\":%q}", err.Error())
}
