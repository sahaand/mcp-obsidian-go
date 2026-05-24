// Package notify broadcasts vault change events from the watcher to
// subscribers (chiefly the WebSocket transport). The Broadcaster
// implements non-blocking fan-out: a slow subscriber drops events
// rather than slowing the publisher, and each drop is logged at WARN.
//
// Layering: notify has no dependency on vault, mcpserver, or
// transport. The watcher (internal/vault) calls Publish; transports
// consume via Subscribe.
package notify
