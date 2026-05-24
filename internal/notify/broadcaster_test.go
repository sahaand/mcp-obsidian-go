package notify

import (
	"sync"
	"testing"
	"time"
)

func TestBroadcaster_PublishToSingleSubscriber(t *testing.T) {
	b := New()
	ch, cancel := b.Subscribe()
	defer cancel()

	b.Publish(Event{Kind: "write", Path: "a.md"})

	select {
	case ev := <-ch:
		if ev.Kind != "write" || ev.Path != "a.md" {
			t.Fatalf("got %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no event received")
	}
}

func TestBroadcaster_FansOutToManySubscribers(t *testing.T) {
	b := New()
	const N = 5
	chans := make([]<-chan Event, N)
	cancels := make([]func(), N)
	for i := range N {
		chans[i], cancels[i] = b.Subscribe()
	}
	defer func() {
		for _, c := range cancels {
			c()
		}
	}()

	if got := b.SubscriberCount(); got != N {
		t.Fatalf("subscriber count=%d want %d", got, N)
	}

	b.Publish(Event{Kind: "create", Path: "x.md"})

	for i, ch := range chans {
		select {
		case ev := <-ch:
			if ev.Path != "x.md" {
				t.Fatalf("subscriber %d got %+v", i, ev)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d got no event", i)
		}
	}
}

func TestBroadcaster_CancelRemovesSubscriber(t *testing.T) {
	b := New()
	ch, cancel := b.Subscribe()
	if got := b.SubscriberCount(); got != 1 {
		t.Fatalf("count=%d", got)
	}
	cancel()
	if got := b.SubscriberCount(); got != 0 {
		t.Fatalf("count after cancel=%d", got)
	}
	// Channel must be closed.
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("channel not closed")
		}
	case <-time.After(time.Second):
		t.Fatal("channel still open after cancel")
	}
	// Second cancel must be a no-op.
	cancel()
}

func TestBroadcaster_PublishAfterCancel(t *testing.T) {
	b := New()
	_, cancel := b.Subscribe()
	cancel()
	// Must not panic; no listeners.
	b.Publish(Event{Kind: "write", Path: "gone.md"})
}

func TestBroadcaster_SlowSubscriberDropsAndContinues(t *testing.T) {
	b := New()
	slow, cancelSlow := b.Subscribe()
	defer cancelSlow()
	fast, cancelFast := b.Subscribe()
	defer cancelFast()

	// Fill the slow subscriber's buffer without reading it.
	for range DefaultSubscriberBuffer + 10 {
		b.Publish(Event{Kind: "write", Path: "burst"})
	}

	// The fast subscriber must have received at least one event.
	select {
	case <-fast:
	case <-time.After(time.Second):
		t.Fatal("fast subscriber starved by slow one")
	}

	// The slow channel should be full but still functional once drained.
	drained := 0
drain:
	for {
		select {
		case <-slow:
			drained++
		default:
			break drain
		}
	}
	if drained == 0 {
		t.Fatal("slow subscriber received nothing")
	}
	if drained > DefaultSubscriberBuffer {
		t.Fatalf("slow subscriber over-received: %d", drained)
	}
}

func TestBroadcaster_ConcurrentPublishAndSubscribe(t *testing.T) {
	b := New()
	const writers = 8
	const events = 100

	var wg sync.WaitGroup
	// Subscribers come and go while publishers run; race detector
	// is the real assertion here.
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range writers {
			_, cancel := b.Subscribe()
			time.Sleep(time.Millisecond)
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		for range events {
			b.Publish(Event{Kind: "write", Path: "p"})
		}
	}()
	wg.Wait()
}

func TestBroadcaster_NilLoggerResets(t *testing.T) {
	b := New()
	b.SetLogger(nil) // must not panic
	b.Publish(Event{Kind: "write", Path: "a"})
}
