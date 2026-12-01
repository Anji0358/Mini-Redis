package store

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestStoreSetAndGet(t *testing.T) {
	store := NewStore()
	store.Set("name", "alice")
	v, ok := store.Get("name")

	if v != "alice" || !ok {
		t.Errorf("get %q, want %q, ok= %t", v, "alice", ok)
	}
}

func TestStoreGetMissingKey(t *testing.T) {
	store := NewStore()
	v, get := store.Get("name")
	if get || v != "" {
		t.Errorf("get %t, want %t, value %q", get, false, v)
	}
}

func TestStoreGetEmptyValue(t *testing.T) {
	store := NewStore()
	store.Set("name", "")
	v, get := store.Get("name")
	if !get || v != "" {
		t.Errorf("get %t, want %t, value %q", get, false, v)
	}
}

func TestStoreDelCountExistingKeyOnce(t *testing.T) {
	store := NewStore()
	store.Set("name", "alice")
	get := store.Del("name", "missing", "name")

	if get != 1 {
		t.Errorf("get %d, want %d", get, 1)
	}

	v, ok := store.Get("name")

	if v != "" || ok {
		t.Errorf("getBool %t, value %q", ok, v)
	}
}

func TestStoreGetAtExpiration(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	store := newStoreWithClock(clock)
	store.Set("name", "alice")
	if !store.Expire("name", 10*time.Second) {
		t.Fatal("Expire returned false for an existing key")
	}

	now = start.Add(9 * time.Second)
	v, ok := store.Get("name")
	if v != "alice" || !ok {
		t.Errorf("v %q, ok %t", v, ok)
	}

	now = start.Add(10 * time.Second)
	v, ok = store.Get("name")
	if v != "" || ok {
		t.Errorf("v %q, ok %t", v, ok)
	}
	if _, exists := store.data["name"]; exists {
		t.Error("expired value remains in store.data after Get")
	}
	if _, exists := store.deadlines["name"]; exists {
		t.Error("expired deadline remains in store.deadlines after Get")
	}
}

func TestStoreExpireMissingKey(t *testing.T) {
	store := NewStore()
	for _, ttl := range []time.Duration{10 * time.Second, 0, -time.Second} {
		if store.Expire("missing", ttl) {
			t.Errorf("Expire for a missing key with TTL %v = true, want false", ttl)
		}
	}
}

func TestStoreSetClearsExpiration(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	store := newStoreWithClock(clock)
	store.Set("name", "alice")
	store.Expire("name", 10*time.Second)

	now = start.Add(5 * time.Second)
	store.Set("name", "bob")

	now = start.Add(11 * time.Second)
	v, ok := store.Get("name")

	if v != "bob" || !ok {
		t.Errorf("value %q, ok %t", v, ok)
	}
}

func TestStoreDelDoesNotCountExpiredKeys(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	store := newStoreWithClock(clock)
	store.Set("expired", "exp")
	store.Set("active", "act")
	getExp := store.Expire("expired", 10*time.Second)
	store.Expire("active", 20*time.Second)
	if !getExp {
		t.Errorf("get %t expected ture", getExp)
	}

	now = start.Add(10 * time.Second)
	getCount := store.Del("expired", "active")
	v, ok := store.Get("active")
	if getCount != 1 || v != "" || ok {
		t.Errorf("getCount %d, value %q, ok %t", getCount, v, ok)
	}

	v, ok = store.data["expired"]
	if v != "" || ok {
		t.Errorf("v %q, ok %t", v, ok)
	}
	v, ok = store.data["active"]
	if v != "" || ok {
		t.Errorf("v %q, ok %t", v, ok)
	}
}
func TestStoreTTL(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	store := newStoreWithClock(clock)

	if get := store.TTL("name"); get != -2 {
		t.Errorf("TTL before Set = %d, want -2", get)
	}

	store.Set("name", "alice")
	if get := store.TTL("name"); get != -1 {
		t.Errorf("TTL without expiration = %d, want -1", get)
	}

	store.Expire("name", 10*time.Second)

	now = start.Add(6500 * time.Millisecond)
	if get := store.TTL("name"); get != 3 {
		t.Errorf("TTL after 6.5s = %d, want 3", get)
	}
	now = start.Add(9500 * time.Millisecond)
	if get := store.TTL("name"); get != 0 {
		t.Errorf("TTL after 9.5s = %d, want 0", get)
	}

	now = start.Add(10 * time.Second)
	if get := store.TTL("name"); get != -2 {
		t.Errorf("TTL after expiration = %d, want -2", get)
	}

	v, ok := store.Get("name")
	if v != "" || ok {
		t.Errorf("value %q,ok %t", v, ok)
	}
}

func TestStoreExpireDeletesImmediately(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	store := newStoreWithClock(clock)
	store.Set("name", "alice")
	store.Expire("name", 10*time.Second)

	get := store.Expire("name", 0)
	if !get {
		t.Errorf("get %t, expected true", get)
	}

	v, ok := store.data["name"]
	if v != "" || ok {
		t.Errorf("v %q,ok %t", v, ok)
	}

	deadline, ok := store.deadlines["name"]
	if v != "" || ok {
		t.Errorf("v %q,ok %t", deadline, ok)
	}
}

func TestStoreExpireWithNegativeTTLDeletesImmediately(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	store := newStoreWithClock(clock)
	store.Set("name", "alice")
	get := store.Expire("name", -10*time.Second)

	if !get {
		t.Errorf("get %t, expected true", get)
	}

	v, ok := store.data["name"]
	if v != "" || ok {
		t.Errorf("v %q,ok %t", v, ok)
	}

	deadline, ok := store.deadlines["name"]
	if v != "" || ok {
		t.Errorf("v %q,ok %t", deadline, ok)
	}
}

func TestStoreConcurrentAccess(t *testing.T) {
	store := NewStore()
	var wg sync.WaitGroup

	for i := 0; i < 8; i++ {
		key := fmt.Sprintf("key-%d", i)
		wg.Go(func() {
			for j := 0; j < 100; j++ {
				value := fmt.Sprintf("value-%d", j)
				store.Set(key, value)
				get, ok := store.Get(key)
				if get != value || !ok {
					t.Errorf("value %q,ok %t", value, ok)
				}
			}
		})
	}

	wg.Wait()

}
