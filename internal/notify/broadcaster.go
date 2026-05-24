package notify

// Event is a normalized change event broadcast to subscribers.
type Event struct {
	Kind string // "create" | "write" | "remove" | "rename"
	Path string // vault-relative
}

// Broadcaster fans Event values out to N subscribers. Phase 0 stub.
type Broadcaster struct{}

// New returns a Broadcaster ready to accept Publish calls.
func New() *Broadcaster { return &Broadcaster{} }
