package providers

import (
	"context"
	"testing"
	"time"
)

func TestWaitReadyReturnsAfterFirstAttempt(t *testing.T) {
	client := &Client{ready: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		client.WaitReady(context.Background())
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("WaitReady returned before the session attempt finished")
	case <-time.After(20 * time.Millisecond):
	}

	client.markReady()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("WaitReady did not return after markReady")
	}
}

func TestWaitReadyHonorsContext(t *testing.T) {
	client := &Client{ready: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	start := time.Now()
	client.WaitReady(ctx)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("WaitReady ignored the context deadline after %v", elapsed)
	}
}

func TestWaitReadyWithoutGateReturnsImmediately(t *testing.T) {
	var client *Client
	client.WaitReady(context.Background())
	(&Client{}).WaitReady(context.Background())
}

func TestMarkReadyIsIdempotent(t *testing.T) {
	client := &Client{ready: make(chan struct{})}
	client.markReady()
	client.markReady()
}
