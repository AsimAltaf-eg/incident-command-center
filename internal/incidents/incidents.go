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

