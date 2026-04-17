package live

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const subscriberBufferSize = 256

const (
	TopicControlPlane  = "control-plane"
	TopicJobs          = "jobs"
	TopicExperiments   = "experiments"
	TopicArtifacts     = "artifacts"
	TopicAudit         = "audit"
	TopicResearch      = "research"
	TopicDiscovery     = "discovery"
	TopicLLM           = "llm"
	TopicPromptVersion = "prompt-versions"
	TopicManifests     = "manifests"
	TopicCouncil       = "council"
	TopicAllocations   = "allocations"
	TopicThreads       = "threads"
	TopicProposals     = "proposals"
	TopicReports       = "reports"
	TopicTaste         = "taste"
	TopicMemory        = "memory"
)

const (
	RefJob        = "job"
	RefExperiment = "experiment"
	RefArtifact   = "artifact"
	RefManifest   = "manifest"
	RefThread     = "thread"
	RefProposal   = "proposal"
)

var supportedTopics = []string{
	TopicAllocations,
	TopicArtifacts,
	TopicAudit,
	TopicControlPlane,
	TopicCouncil,
	TopicDiscovery,
	TopicExperiments,
	TopicJobs,
	TopicLLM,
	TopicManifests,
	TopicMemory,
	TopicPromptVersion,
	TopicProposals,
	TopicReports,
	TopicResearch,
	TopicTaste,
	TopicThreads,
}

type Ref struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type UpdateEvent struct {
	Type   string    `json:"type"`
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Topics []string  `json:"topics"`
	Refs   []Ref     `json:"refs,omitempty"`
	Reason string    `json:"reason"`
}

type HelloMessage struct {
	Type   string    `json:"type"`
	At     time.Time `json:"at"`
	Topics []string  `json:"topics"`
}

type SubscribeMessage struct {
	Type   string   `json:"type"`
	Topics []string `json:"topics"`
	Refs   []Ref    `json:"refs,omitempty"`
}

type Subscription struct {
	topics map[string]struct{}
	refs   map[Ref]struct{}
}

func NewSubscription(topics []string, refs []Ref) Subscription {
	out := Subscription{
		topics: make(map[string]struct{}),
		refs:   make(map[Ref]struct{}),
	}
	for _, topic := range NormalizeTopics(topics) {
		out.topics[topic] = struct{}{}
	}
	for _, ref := range NormalizeRefs(refs) {
		out.refs[ref] = struct{}{}
	}
	return out
}

func (s Subscription) Matches(event UpdateEvent) bool {
	if len(s.topics) == 0 && len(s.refs) == 0 {
		return false
	}
	for _, topic := range event.Topics {
		if _, ok := s.topics[topic]; ok {
			return true
		}
	}
	for _, ref := range event.Refs {
		if _, ok := s.refs[ref]; ok {
			return true
		}
	}
	return false
}

type Broker struct {
	mu          sync.RWMutex
	nextID      uint64
	subscribers map[uint64]chan UpdateEvent
}

func NewBroker() *Broker {
	return &Broker{
		subscribers: make(map[uint64]chan UpdateEvent),
	}
}

func (b *Broker) Subscribe() (uint64, <-chan UpdateEvent, func()) {
	if b == nil {
		return 0, nil, func() {}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.nextID++
	id := b.nextID
	ch := make(chan UpdateEvent, subscriberBufferSize)
	b.subscribers[id] = ch

	unsubscribe := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if existing, ok := b.subscribers[id]; ok {
			delete(b.subscribers, id)
			close(existing)
		}
	}

	return id, ch, unsubscribe
}

func (b *Broker) Publish(event UpdateEvent) {
	if b == nil {
		return
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, ch := range b.subscribers {
		select {
		case ch <- event:
		default:
		}
	}
}

func NewUpdate(reason string, topics []string, refs ...Ref) UpdateEvent {
	return UpdateEvent{
		Type:   "update",
		ID:     uuid.NewString(),
		At:     time.Now().UTC(),
		Topics: NormalizeTopics(topics),
		Refs:   NormalizeRefs(refs),
		Reason: strings.TrimSpace(reason),
	}
}

func SupportedTopics() []string {
	out := make([]string, len(supportedTopics))
	copy(out, supportedTopics)
	return out
}

func NormalizeTopics(topics []string) []string {
	if len(topics) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(topics))
	out := make([]string, 0, len(topics))
	for _, topic := range topics {
		normalized := strings.TrimSpace(topic)
		if normalized == "" {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	sort.Strings(out)
	return out
}

func NormalizeRefs(refs []Ref) []Ref {
	if len(refs) == 0 {
		return nil
	}

	seen := make(map[Ref]struct{}, len(refs))
	out := make([]Ref, 0, len(refs))
	for _, ref := range refs {
		normalized := Ref{
			Kind: strings.TrimSpace(ref.Kind),
			ID:   strings.TrimSpace(ref.ID),
		}
		if normalized.Kind == "" || normalized.ID == "" {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind == out[j].Kind {
			return out[i].ID < out[j].ID
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}
