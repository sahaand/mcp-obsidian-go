package notify

import (
	"log/slog"
	"sync"
)

// Event is a normalized change event broadcast to subscribers.
type Event struct {
	Kind string // "create" | "write" | "remove" | "rename"
	Path string // vault-relative
}

// DefaultSubscriberBuffer is the channel capacity used by Subscribe.
// Subscribers that fall behind by more than this number of events
// receive drops; the Broadcaster logs a WARN per drop and continues.
const DefaultSubscriberBuffer = 64

// Broadcaster fans Event values out to N subscribers. Publish never
// blocks the producer: if a subscriber's channel is full the event is
// dropped for that subscriber only and a WARN is logged.
type Broadcaster struct {
	log *slog.Logger

	mu     sync.RWMutex
	subs   map[uint64]chan Event
	nextID uint64
}

// New returns a Broadcaster ready to accept Publish calls. log may be
// nil; a discarding logger is used in that case.
func New() *Broadcaster {
	return &Broadcaster{
		log:  slog.New(slog.DiscardHandler),
		subs: make(map[uint64]chan Event),
	}
}

// SetLogger replaces the broadcaster's structured logger. Pass nil to
// reset to the discarding default.
func (b *Broadcaster) SetLogger(l *slog.Logger) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if l == nil {
		b.log = slog.New(slog.DiscardHandler)
		return
	}
	b.log = l
}

// Subscribe registers a new subscriber and returns its receive channel
// and a cancel function. The cancel function closes the channel and
// removes the subscriber; it is safe to call more than once.
func (b *Broadcaster) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, DefaultSubscriberBuffer)
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.subs[id] = ch
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			if existing, ok := b.subs[id]; ok {
				delete(b.subs, id)
				close(existing)
			}
			b.mu.Unlock()
		})
	}
	return ch, cancel
}

// Publish delivers ev to every current subscriber without blocking.
// Subscribers whose buffers are full receive a drop and a WARN log
// line; the publisher continues without back-pressure.
func (b *Broadcaster) Publish(ev Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for id, ch := range b.subs {
		select {
		case ch <- ev:
		default:
			b.log.Warn("notify: subscriber buffer full; dropping event",
				"subscriber", id,
				"kind", ev.Kind,
				"path", ev.Path,
			)
		}
	}
}

// SubscriberCount returns the current number of subscribers. Intended
// for tests and observability.
func (b *Broadcaster) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subs)
}
