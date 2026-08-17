package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/planner"
	"stormbridge/internal/service"
	"stormbridge/internal/store"
)

type Server struct {
	store     *store.Store
	incidents *service.IncidentService
	shelters  *service.ShelterService
	inventory *service.InventoryService
	convoys   *service.ConvoyService
	reports   *service.ReportService
	logger    *slog.Logger
	mux       *http.ServeMux
}

func New(store *store.Store, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	server := &Server{
		store:     store,
		incidents: service.NewIncidentService(store),
		shelters:  service.NewShelterService(store),
		inventory: service.NewInventoryService(store),
		convoys:   service.NewConvoyService(store, planner.DefaultPolicy()),
		reports:   service.NewReportService(store),
		logger:    logger,
		mux:       http.NewServeMux(),
	}
	server.routes()
	return server
}

func (s *Server) Handler() http.Handler {
	return requestLogger(s.logger, recoverer(s.logger, s.mux))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /api/v1/dashboard", s.dashboard)
	s.mux.HandleFunc("GET /api/v1/incidents", s.listIncidents)
	s.mux.HandleFunc("POST /api/v1/incidents", s.createIncident)
	s.mux.HandleFunc("GET /api/v1/incidents/{id}", s.getIncident)
	s.mux.HandleFunc("POST /api/v1/incidents/{id}/transition", s.transitionIncident)
	s.mux.HandleFunc("POST /api/v1/incidents/{id}/shelter", s.setPrimaryShelter)
	s.mux.HandleFunc("GET /api/v1/shelters", s.listShelters)
	s.mux.HandleFunc("POST /api/v1/shelters", s.createShelter)
	s.mux.HandleFunc("POST /api/v1/shelters/{id}/admit", s.admitShelter)
	s.mux.HandleFunc("GET /api/v1/inventory", s.listInventory)
	s.mux.HandleFunc("POST /api/v1/inventory", s.stockInventory)
	s.mux.HandleFunc("POST /api/v1/inventory/reservations", s.reserveInventory)
	s.mux.HandleFunc("POST /api/v1/inventory/reservations/batch", s.reserveInventoryBatch)
	s.mux.HandleFunc("POST /api/v1/inventory/reservations/{id}/release", s.releaseReservation)
	s.mux.HandleFunc("POST /api/v1/inventory/reservations/{id}/commit", s.commitReservation)
	s.mux.HandleFunc("POST /api/v1/convoys", s.createConvoy)
	s.mux.HandleFunc("POST /api/v1/convoys/{id}/assign", s.assignConvoy)
	s.mux.HandleFunc("POST /api/v1/convoys/{id}/advance", s.advanceConvoy)
	s.mux.HandleFunc("GET /api/v1/audit", s.audit)
}

func actor(request *http.Request) string {
	value := strings.TrimSpace(request.Header.Get("X-Stormbridge-Actor"))
	if value == "" {
		return "http-anonymous"
	}
	return value
}

func decodeJSON(response http.ResponseWriter, request *http.Request, target any) bool {
	request.Body = http.MaxBytesReader(response, request.Body, 1<<20)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(response, fmt.Errorf("%w: invalid JSON body: %v", domain.ErrInvalid, err))
		return false
	}
	return true
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}

func writeError(response http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	switch {
	case errors.Is(err, domain.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, domain.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, domain.ErrDuplicate):
		status, code = http.StatusConflict, "duplicate"
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrCapacityExceeded), errors.Is(err, domain.ErrInsufficientStock), errors.Is(err, domain.ErrShelterRequired):
		status, code = http.StatusConflict, "conflict"
	case errors.Is(err, context.Canceled):
		status, code = 499, "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		status, code = http.StatusGatewayTimeout, "deadline_exceeded"
	}
	writeJSON(response, status, map[string]any{"error": code, "message": err.Error()})
}

func (s *Server) health(response http.ResponseWriter, _ *http.Request) {
	snapshot, err := s.store.Snapshot()
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"ok": true, "revision": snapshot.Revision, "updated_at": snapshot.UpdatedAt})
}

func (s *Server) dashboard(response http.ResponseWriter, _ *http.Request) {
	report, err := s.reports.Dashboard()
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, report)
}

func (s *Server) listIncidents(response http.ResponseWriter, request *http.Request) {
	incidents, err := s.store.ListIncidents(domain.IncidentStatus(request.URL.Query().Get("status")))
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"items": incidents, "count": len(incidents)})
}

func (s *Server) getIncident(response http.ResponseWriter, request *http.Request) {
	incident, err := s.store.Incident(request.PathValue("id"))
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, incident)
}

func (s *Server) createIncident(response http.ResponseWriter, request *http.Request) {
	var input service.ReportIncidentInput
	if !decodeJSON(response, request, &input) {
		return
	}
	incident, err := s.incidents.Report(actor(request), input)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, incident)
}

func (s *Server) transitionIncident(response http.ResponseWriter, request *http.Request) {
	var input struct {
		Status          domain.IncidentStatus `json:"status"`
		ExpectedVersion int64                 `json:"expected_version"`
	}
	if !decodeJSON(response, request, &input) {
		return
	}
	incident, err := s.incidents.Transition(actor(request), request.PathValue("id"), input.Status, input.ExpectedVersion)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, incident)
}

func (s *Server) setPrimaryShelter(response http.ResponseWriter, request *http.Request) {
	var input struct {
		ShelterID string `json:"shelter_id"`
	}
	if !decodeJSON(response, request, &input) {
		return
	}
	incident, err := s.incidents.SetPrimaryShelter(actor(request), request.PathValue("id"), input.ShelterID)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, incident)
}

func (s *Server) listShelters(response http.ResponseWriter, request *http.Request) {
	available, _ := strconv.ParseBool(request.URL.Query().Get("available"))
	items, err := s.store.ListShelters(request.URL.Query().Get("county"), available)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) createShelter(response http.ResponseWriter, request *http.Request) {
	var input domain.Shelter
	if !decodeJSON(response, request, &input) {
		return
	}
	item, err := s.shelters.Register(actor(request), input)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, item)
}

func (s *Server) admitShelter(response http.ResponseWriter, request *http.Request) {
	var input struct {
		People      int `json:"people"`
		MedicalBeds int `json:"medical_beds"`
	}
	if !decodeJSON(response, request, &input) {
		return
	}
	item, err := s.shelters.Admit(actor(request), request.PathValue("id"), input.People, input.MedicalBeds)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, item)
}

func (s *Server) listInventory(response http.ResponseWriter, request *http.Request) {
	items, err := s.store.ListInventory(request.URL.Query().Get("warehouse"))
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) stockInventory(response http.ResponseWriter, request *http.Request) {
	var input service.StockInput
	if !decodeJSON(response, request, &input) {
		return
	}
	item, err := s.inventory.Stock(actor(request), input)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, item)
}

func (s *Server) reserveInventory(response http.ResponseWriter, request *http.Request) {
	var input service.ReserveRequest
	if !decodeJSON(response, request, &input) {
		return
	}
	reservation, err := s.inventory.Reserve(actor(request), input)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, reservation)
}

func (s *Server) reserveInventoryBatch(response http.ResponseWriter, request *http.Request) {
	var input struct {
		Requests []service.ReserveRequest `json:"requests"`
	}
	if !decodeJSON(response, request, &input) {
		return
	}
	results, err := s.inventory.ReserveBatch(actor(request), input.Requests)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) releaseReservation(response http.ResponseWriter, request *http.Request) {
	reservation, err := s.inventory.Release(actor(request), request.PathValue("id"))
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, reservation)
}

func (s *Server) commitReservation(response http.ResponseWriter, request *http.Request) {
	reservation, err := s.inventory.Commit(actor(request), request.PathValue("id"))
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, reservation)
}

func (s *Server) createConvoy(response http.ResponseWriter, request *http.Request) {
	var input domain.Convoy
	if !decodeJSON(response, request, &input) {
		return
	}
	convoy, err := s.convoys.Register(actor(request), input)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, convoy)
}

func (s *Server) assignConvoy(response http.ResponseWriter, request *http.Request) {
	var input service.AssignmentRequest
	if !decodeJSON(response, request, &input) {
		return
	}
	input.ConvoyID = request.PathValue("id")
	assignment, err := s.convoys.Assign(request.Context(), actor(request), input)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, assignment)
}

func (s *Server) advanceConvoy(response http.ResponseWriter, request *http.Request) {
	var input struct {
		Status domain.ConvoyStatus `json:"status"`
	}
	if !decodeJSON(response, request, &input) {
		return
	}
	convoy, err := s.convoys.Advance(actor(request), request.PathValue("id"), input.Status)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, convoy)
}

func (s *Server) audit(response http.ResponseWriter, request *http.Request) {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	items, err := s.store.AuditEvents(limit)
	if err != nil {
		writeError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func requestLogger(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		start := time.Now()
		next.ServeHTTP(response, request)
		logger.Info("http request", "method", request.Method, "path", request.URL.Path, "duration", time.Since(start))
	})
}

func recoverer(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic while serving request", "panic", recovered, "path", request.URL.Path)
				writeJSON(response, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": "request failed"})
			}
		}()
		next.ServeHTTP(response, request)
	})
}
