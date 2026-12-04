package sshutil

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestCommandConfigCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		cache := commandConfigCache{targets: make(map[string]*commandConfigEntry), inspect: func(_ context.Context, target string) (bool, error) {
			calls.Add(1)
			time.Sleep(time.Second)
			switch target {
			case "legacy":
				return false, nil
			case "invalid":
				return false, errors.New("invalid config")
			default:
				return true, nil
			}
		}}
		get := func(target string) {
			pinned, err := cache.get(t.Context(), target)
			if pinned != (target == "node") || (err != nil) != (target == "invalid") {
				t.Errorf("%s: pinned=%t, err=%v", target, pinned, err)
			}
		}
		for range 5 {
			go get("node")
		}
		time.Sleep(2 * time.Second)
		get("node")
		if calls.Load() != 1 {
			t.Fatal("concurrent commands should share an inspection", calls.Load())
		}
		time.Sleep(commandConfigTTL)
		get("node")
		if calls.Load() != 2 {
			t.Fatal("expired inspection reused")
		}
		for range 2 {
			get("legacy")
			get("invalid")
		}
		if calls.Load() != 6 {
			t.Fatal("legacy or failed inspection was cached", calls.Load())
		}
	})
}
