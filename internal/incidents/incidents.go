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

