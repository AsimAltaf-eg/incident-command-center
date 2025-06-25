"""
Enhanced incidents module.
"""
package incidents

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Incident struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Severity  string    `json:"severity"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type Event struct {
	ID         int64     `json:"id"`
	IncidentID string    `json:"incident_id"`
	Kind       string    `json:"kind"`
	Author     string    `json:"author"`
	Message    string    `json:"message"`
	At         time.Time `json:"at"`
}

type Hub struct {
	mu          sync.RWMutex
	incidents   map[string]Incident
	events      map[string][]Event
	subscribers map[string]map[chan Event]struct{}
	nextID      atomic.Int64
	maxEvents   int
}

func NewHub(maxEvents int) *Hub {
	if maxEvents < 10 {
		maxEvents = 10
	}
	return &Hub{
		incidents:   make(map[string]Incident),
		events:      make(map[string][]Event),
		subscribers: make(map[string]map[chan Event]struct{}),
		maxEvents:   maxEvents,
	}
}

func (h *Hub) Create(title, severity string) (Incident, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 160 {
		return Incident{}, errors.New("title must contain 1 to 160 characters")
	}
	if severity != "sev1" && severity != "sev2" && severity != "sev3" {
		return Incident{}, errors.New("severity must be sev1, sev2, or sev3")
	}
	id := randomID()
	incident := Incident{ID: id, Title: title, Severity: severity, Status: "open", CreatedAt: time.Now().UTC()}
	h.mu.Lock()
	h.incidents[id] = incident
	h.mu.Unlock()
	return incident, nil
}

func (h *Hub) List() []Incident {
	h.mu.RLock()
	defer h.mu.RUnlock()
	result := make([]Incident, 0, len(h.incidents))
	for _, incident := range h.incidents {
		result = append(result, incident)
	}
	return result
}

func (h *Hub) Append(incidentID, kind, author, message string) (Event, error) {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 2_000 {
		return Event{}, errors.New("message must contain 1 to 2000 characters")
	}
	if kind != "update" && kind != "decision" && kind != "presence" && kind != "resolved" {
		return Event{}, errors.New("unsupported event kind")
	}

	h.mu.Lock()
	incident, ok := h.incidents[incidentID]
	if !ok {
		h.mu.Unlock()
		return Event{}, osNotExist{}
	}
	if kind == "resolved" {
		incident.Status = "resolved"
		h.incidents[incidentID] = incident
	}
	event := Event{ID: h.nextID.Add(1), IncidentID: incidentID, Kind: kind, Author: author, Message: message, At: time.Now().UTC()}
	h.events[incidentID] = append(h.events[incidentID], event)
	if overflow := len(h.events[incidentID]) - h.maxEvents; overflow > 0 {
		h.events[incidentID] = append([]Event(nil), h.events[incidentID][overflow:]...)
	}
	for subscriber := range h.subscribers[incidentID] {
		select {
		case subscriber <- event:
		default:
			close(subscriber)
			delete(h.subscribers[incidentID], subscriber)
		}
	}
	h.mu.Unlock()
	return event, nil
}

func (h *Hub) Subscribe(incidentID string, after int64) ([]Event, <-chan Event, func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.incidents[incidentID]; !ok {
		return nil, nil, nil, osNotExist{}
	}
	replay := make([]Event, 0)
	for _, event := range h.events[incidentID] {
		if event.ID > after {
			replay = append(replay, event)
		}
	}
	channel := make(chan Event, 32)
	if h.subscribers[incidentID] == nil {
		h.subscribers[incidentID] = make(map[chan Event]struct{})
	}
	h.subscribers[incidentID][channel] = struct{}{}
	cancel := func() {
		h.mu.Lock()
		if _, ok := h.subscribers[incidentID][channel]; ok {
			delete(h.subscribers[incidentID], channel)
			close(channel)
		}
		h.mu.Unlock()
	}
	return replay, channel, cancel, nil
}

type osNotExist struct{}

func (osNotExist) Error() string { return "not found" }

func IsNotFound(err error) bool {
	var target osNotExist
	return errors.As(err, &target)
}

type API struct {
	hub    *Hub
	tokens map[string]string
}

func NewAPI(hub *Hub, tokens map[string]string) *API { return &API{hub: hub, tokens: tokens} }

func (a *API) Handler(static http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/incidents", a.authorize("viewer", a.list))
	mux.HandleFunc("POST /api/incidents", a.authorize("responder", a.create))
	mux.HandleFunc("POST /api/incidents/{id}/events", a.authorize("responder", a.appendEvent))
	mux.HandleFunc("GET /api/incidents/{id}/stream", a.authorize("viewer", a.stream))
	if static != nil {
		mux.Handle("/", static)
	}
	return mux
}

func (a *API) authorize(required string, next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		role, ok := a.tokens[token]
		allowed := ok && (required == "viewer" || role == "admin" || role == "responder")
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		next(w, r, role)
	}
}

func (a *API) list(w http.ResponseWriter, _ *http.Request, _ string) {
	writeJSON(w, http.StatusOK, map[string]any{"incidents": a.hub.List()})
}

func (a *API) create(w http.ResponseWriter, r *http.Request, role string) {
	var input struct {
		Title    string `json:"title"`
		Severity string `json:"severity"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	incident, err := a.hub.Create(input.Title, input.Severity)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_, _ = a.hub.Append(incident.ID, "update", role, "incident opened")
	writeJSON(w, http.StatusCreated, incident)
}

func (a *API) appendEvent(w http.ResponseWriter, r *http.Request, role string) {
	var input struct {
		Kind    string `json:"kind"`
		Author  string `json:"author"`
		Message string `json:"message"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if input.Author == "" {
		input.Author = role
	}
	event, err := a.hub.Append(r.PathValue("id"), input.Kind, input.Author, input.Message)
	if IsNotFound(err) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "incident not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, event)
}

func (a *API) stream(w http.ResponseWriter, r *http.Request, _ string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}
	after, _ := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	replay, events, cancel, err := a.hub.Subscribe(r.PathValue("id"), after)
	if IsNotFound(err) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "incident not found"})
		return
	}
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	writeEvent := func(event Event) bool {
		data, _ := json.Marshal(event)
		_, err := fmt.Fprintf(w, "id: %d\nevent: incident\ndata: %s\n\n", event.ID, data)
		flusher.Flush()
		return err == nil
	}
	for _, event := range replay {
		if !writeEvent(event) {
			return
		}
	}
	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case event, open := <-events:
			if !open || !writeEvent(event) {
				return
			}
		case <-keepAlive.C:
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, value any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(value)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func randomID() string {
	var value [10]byte
	_, _ = rand.Read(value[:])
	return hex.EncodeToString(value[:])
}

