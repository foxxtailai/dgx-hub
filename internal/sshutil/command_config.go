package sshutil

import (
	"context"
	"sync"
	"time"
)

const commandConfigTTL = time.Minute

type commandConfigEntry struct {
	done    chan struct{}
	expires time.Time
	pinned  bool
	err     error
	aborted bool
}

type commandConfigCache struct {
	mu      sync.Mutex
	targets map[string]*commandConfigEntry
	inspect func(context.Context, string) (bool, error)
}

var commandConfigs = commandConfigCache{targets: make(map[string]*commandConfigEntry), inspect: inspectBackgroundConfig}

// CommandSessionArgs returns a new argument slice for non-forwarding commands.
// A cached validation can only be used with options that enforce the checked
// settings on the real invocation, even if the user's SSH config has changed.
func CommandSessionArgs(ctx context.Context, target string) ([]string, error) {
	pinned, err := commandConfigs.get(ctx, target)
	if err != nil {
		return nil, err
	}
	return commandSessionArgs(pinned), nil
}

func commandSessionArgs(pinned bool) []string {
	args := append(BaseArgs(), "-o", "ClearAllForwardings=yes")
	if pinned {
		args = append(args, "-o", "ForkAfterAuthentication=no", "-o", "StdinNull=no", "-o", "SessionType=default")
	}
	return args
}

func (c *commandConfigCache) get(ctx context.Context, target string) (bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		c.mu.Lock()
		now := time.Now()
		entry := c.targets[target]
		if entry != nil && (entry.expires.IsZero() || now.Before(entry.expires)) {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-entry.done:
				if entry.aborted {
					continue
				}
				return entry.pinned, entry.err
			}
		}
		for key, old := range c.targets {
			if !old.expires.IsZero() && !now.Before(old.expires) {
				delete(c.targets, key)
			}
		}
		entry = &commandConfigEntry{done: make(chan struct{})}
		c.targets[target] = entry
		c.mu.Unlock()

		pinned, err := c.inspect(ctx, target)
		c.mu.Lock()
		entry.pinned, entry.err, entry.aborted = pinned, err, ctx.Err() != nil
		if pinned && err == nil && !entry.aborted {
			entry.expires = time.Now().Add(commandConfigTTL)
		} else {
			// Failures and older clients that cannot enforce every option
			// must be rechecked on the next operation.
			delete(c.targets, target)
		}
		close(entry.done)
		c.mu.Unlock()
		return pinned, err
	}
}
