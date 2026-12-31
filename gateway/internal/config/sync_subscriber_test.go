package config

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type observingCache struct {
	recordingRouterCache
	clears chan struct{}
}

func (c *observingCache) Clear() { c.clears <- struct{}{} }

// Only disconnect subscribers on the isolated test server.
func TestSubscriberClearsOnAutomaticResubscribe(t *testing.T) {
	bin, err := exec.LookPath("redis-server")
	if err != nil {
		t.Skip("redis-server not installed")
	}
	// Short path for macOS AF_UNIX.
	dir, err := os.MkdirTemp("", "sub-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "r.sock")
	cmd := exec.Command(bin, "--port", "0", "--unixsocket", socket, "--save", "", "--appendonly", "no")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	client := redis.NewClient(&redis.Options{Network: "unix", Addr: socket, DialTimeout: time.Second})
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for client.Ping(ctx).Err() != nil {
		if ctx.Err() != nil {
			t.Fatal("test Redis did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cache := &observingCache{clears: make(chan struct{}, 4)}
	sub := NewSubscriber(client, NewSyncHandler(cache, nil), nil)
	done := make(chan error, 1)
	go func() { done <- sub.Run(ctx) }()
	defer func() { cancel(); <-done }()
	for {
		counts, err := client.PubSubNumSub(ctx, RedisGatewayConfigSyncTopic).Result()
		if err != nil {
			t.Fatal(err)
		}
		if counts[RedisGatewayConfigSyncTopic] == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n, err := client.Do(ctx, "CLIENT", "KILL", "TYPE", "pubsub").Int(); err != nil || n != 1 {
		t.Fatalf("disconnect subscribers: %d %v", n, err)
	}
	select {
	case <-cache.clears:
	case <-ctx.Done():
		t.Fatal("automatic resubscription did not clear the local cache")
	}
}
