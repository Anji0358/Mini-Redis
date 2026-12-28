package store

import (
	"testing"
	"time"
)

func TestStoreSetAndGet(t *testing.T) {
	store := NewStore()
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)
	got, ok := store.Get(inputKey)
	if got != inputValue || !ok {
		t.Fatalf("got: %q, want: %q, ok: %v", got, inputValue, ok)
	}
}

func TestStoreGetMissingKey(t *testing.T) {
	store := NewStore()
	inputKey := "missing"
	_, ok := store.Get(inputKey)
	if ok {
		t.Fatalf("ok: %v", ok)
	}
}

func TestStoreGetEmptyValue(t *testing.T) {
	store := NewStore()
	inputKey := "empty"
	inputValue := ""
	store.Set(inputKey, inputValue)
	got, ok := store.Get(inputKey)
	if got != inputValue || !ok {
		t.Fatalf("got: %q, want: %q, ok: %v", got, inputValue, ok)
	}
}

func TestStoreDelete(t *testing.T) {
	store := NewStore()
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)

	if got, exsists := store.Get(inputKey); got != inputValue || !exsists {
		t.Fatalf("got: %q, want: %q, ok: %v", got, inputValue, exsists)
	}

	expect := 1
	ok := store.Del(inputKey)
	if ok != expect {
		t.Fatalf("ok :%v", ok)
	}

	if _, exsists := store.Get(inputKey); exsists {
		t.Fatalf("exsists: %v ,after delete want:key missing", exsists)
	}
}

func TestStoreDelMissingKey(t *testing.T) {
	store := NewStore()
	missingKey := "missing"
	if got, exsists := store.Get(missingKey); exsists {
		t.Fatalf("exsists: %v,got: %q", exsists, got)
	}

	expect := 0
	ok := store.Del(missingKey)
	if ok != expect {
		t.Fatalf("failed for deleteing")
	}
}

func TestStoreDelMultipleKeys(t *testing.T) {
	store := NewStore()
	inputKey1 := "a"
	inputValue1 := "Alice"
	store.Set(inputKey1, inputValue1)

	inputKey2 := "b"
	inputValue2 := "Bob"
	store.Set(inputKey2, inputValue2)

	expect := 2
	got := store.Del(inputKey1, inputKey2)

	if got != expect {
		t.Fatalf("got: %d", got)
	}

	if gotValue, exsists := store.Get(inputKey1); exsists {
		t.Fatalf("got: %q,want: %q, exsists: %v", gotValue, inputValue1, exsists)
	}

	if gotValue, exsists := store.Get(inputKey2); exsists {
		t.Fatalf("got: %q,want: %q, exsists: %v", gotValue, inputValue1, exsists)
	}
}

func TestStoreExpire(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}

	store := NewStoreWithClock(clock)
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)

	duration := int64(10)

	if ok := store.Expire("name", duration); !ok {
		t.Fatal("Expire failed")
	}

	if got := store.TTL(inputKey); got != duration {
		t.Fatalf("got: %q, want(ramaing time): %q", got, duration)
	}
}

func TestStoreExpireMissingKey(t *testing.T) {
	store := NewStore()
	inputKey := "missing"
	duration := int64(10)
	ok := store.Expire(inputKey, duration)

	if ok {
		t.Errorf("Expire(%q) = true, want false", inputKey)
	}

	if _, exsists := store.Get(inputKey); exsists {
		t.Errorf("Get(%q) after Expire: key exists, want missing", inputKey)
	}
}

func TestStoreExpireWithZeroSecondsDeletesKey(t *testing.T) {
	store := NewStore()
	inputKey := "name"
	inputValue := "alice"
	store.Set(inputKey, inputValue)
	duration := int64(0)
	ok := store.Expire(inputKey, duration)
	if !ok {
		t.Errorf("Expire(%q) = true, want true", inputKey)
	}

	if _, exsists := store.Get(inputKey); exsists {
		t.Errorf("Get(%q) after Expire: key exists, want missing", inputKey)
	}
}

func TestStoreTTLRemovesExpiredKey(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	store := NewStoreWithClock(clock)
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)

	duration := int64(10)
	ok := store.Expire(inputKey, duration)
	now = start.Add(time.Duration(duration) * time.Second)
	got := store.TTL(inputKey)

	if !ok || got != -2 {
		t.Fatalf("ok: %v, got: %d", ok, got)
	}

	if gotData, ok := store.data[inputKey]; ok {
		t.Fatalf("gotData:%q ,ok:%v", gotData.expiresAt, ok)
	}

}

func TestStoreGetAtExpirationDeadline(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	// 呼ばれるたびに、その時点の now を返す時計。
	clock := func() time.Time {
		return now
	}

	store := NewStoreWithClock(clock)
	store.Set("name", "Alice")

	if ok := store.Expire("name", 10); !ok {
		t.Fatal("Expire failed")
	}

	// 期限設定後、Get が参照する時計を期限ちょうどまで進める。
	now = start.Add(10 * time.Second)

	if _, exists := store.Get("name"); exists {
		t.Fatal("Get at expiration deadline: key exists, want missing")
	}
}

func TestStoreExpireAtExpirationDeadLine(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}

	store := NewStoreWithClock(clock)
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)

	if ok := store.Expire("name", 10); !ok {
		t.Fatal("Expire failed")
	}

	now = start.Add(10 * time.Second)

	duration := int64(5)

	if ok := store.Expire(inputKey, duration); ok {
		t.Fatal("Expire at expiration deadline: false")
	}
}

func TestStoreSetAtExpirationDeadLine(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}

	store := NewStoreWithClock(clock)
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)

	if ok := store.Expire("name", 10); !ok {
		t.Fatal("Expire failed")
	}
	now = start.Add(10 * time.Second)

	newValue := "Bob"
	store.Set(inputKey, newValue)
	//残り時間が設定されていないことをテストする行を追加
	if got, ok := store.Get(inputKey); got != newValue || !ok {
		t.Fatalf("got: %q, want: %q", got, newValue)
	}
}

func TestStoreTTLAtExpirationDeadLine(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}

	store := NewStoreWithClock(clock)
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)

	if ok := store.Expire(inputKey, 10); !ok {
		t.Fatal("Expire failed")
	}

	now = start.Add(10 * time.Second)

	if got := store.TTL(inputKey); got != -2 {
		t.Fatalf("got: %d", got)
	}
}

func TestStoreTTLMissingKey(t *testing.T) {
	store := NewStore()
	missingKey := "missing"
	got := store.TTL(missingKey)
	expect := -2
	if got != int64(expect) {
		t.Fatalf("got: %d, expect: %d", got, expect)
	}
}

func TestStoreDelAtExpirationDeadLine(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}

	store := NewStoreWithClock(clock)
	store.Set("name", "Alice")

	if ok := store.Expire("name", 10); !ok {
		t.Fatal("Expire failed")
	}

	now = start.Add(10 * time.Second)

	if got := store.Del("name"); got != 0 {
		t.Fatalf("Del at expiration deadline = %d, want 0", got)
	}
}

func TestTTLWithoutExpiration(t *testing.T) {
	store := NewStore()
	inputKey := "name"
	inputVal := "Alice"
	store.Set(inputKey, inputVal)

	expect := -1
	got := store.TTL(inputKey)
	if got != int64(expect) {
		t.Fatalf("got: %d, expect: %d", got, expect)
	}

	gotVal, exsists := store.Get(inputKey)
	if gotVal != inputVal || !exsists {
		t.Fatalf("exsists: %v, gotVal: %q, want: %q", exsists, gotVal, inputVal)
	}
}

func TestStoreDelDuplicateKeys(t *testing.T) {
	store := NewStore()
	inputKey := "name"
	inputVal := "Alice"
	store.Set(inputKey, inputVal)

	expect := 1
	if got := store.Del(inputKey, inputKey); got != expect {
		t.Fatalf("got: %d, expect: %d", got, expect)
	}
}

func TestStoreSetClearsExpiration(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}

	inputKey := "name"
	inputVal := "Alice"
	store := NewStoreWithClock(clock)
	store.Set(inputKey, inputVal)

	if ok := store.Expire("name", 10); !ok {
		t.Fatal("Expire failed")
	}

	store.Set(inputKey, inputVal)

	expect := -1
	if got := store.TTL(inputKey); got != int64(expect) {
		t.Fatalf("got: %d, expect: %d", got, expect)
	}
}

func TestStoreTTLWithLessThanOneSecondRemaining(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	store := NewStoreWithClock(func() time.Time {
		return now
	})
	store.Set("name", "Alice")

	if ok := store.Expire("name", 10); !ok {
		t.Fatal("Expire failed")
	}

	// 期限まで残り 500 ミリ秒。
	now = start.Add(9500 * time.Millisecond)

	if got := store.TTL("name"); got != 0 {
		t.Fatalf("TTL = %d, want 0", got)
	}

	if got, exists := store.Get("name"); !exists || got != "Alice" {
		t.Fatalf("Get = %q, exists = %v; want %q, true", got, exists, "Alice")
	}
}

func TestStoreDelUsesSameTimeForAllKeys(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	deadline := start.Add(10 * time.Second)
	clockCalls := 0
	setup := true

	clock := func() time.Time {
		if setup {
			return start
		}
		clockCalls++
		if clockCalls == 1 {
			return deadline.Add(-time.Nanosecond)
		}
		return deadline
	}

	store := NewStoreWithClock(clock)
	store.Set("a", "Alice")
	store.Set("b", "Bob")

	if ok := store.Expire("a", 10); !ok {
		t.Fatal("Expire(a) failed")
	}
	if ok := store.Expire("b", 10); !ok {
		t.Fatal("Expire(b) failed")
	}

	setup = false
	if got := store.Del("a", "b"); got != 2 {
		t.Fatalf("Del = %d, want 2", got)
	}
}

func TestStoreExpireUsesSameTimeForCheckAndDeadline(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start
	advanceOnRead := false

	clock := func() time.Time {
		current := now
		if advanceOnRead {
			now = now.Add(time.Second)
		}
		return current
	}

	store := NewStoreWithClock(clock)
	store.Set("name", "Alice")

	// 開始時刻から 10 秒後を最初の期限にする。
	if ok := store.Expire("name", 10); !ok {
		t.Fatal("initial Expire failed")
	}

	// 期限内の 5 秒後に、期限をさらに 10 秒に更新する。
	now = start.Add(5 * time.Second)
	advanceOnRead = true

	if ok := store.Expire("name", 10); !ok {
		t.Fatal("Expire before deadline failed")
	}

	// 新しい期限は、Expire が取得した 5 秒後を基準に 15 秒後。
	advanceOnRead = false
	now = start.Add(5 * time.Second)

	if got := store.TTL("name"); got != 10 {
		t.Fatalf("TTL after Expire = %d, want 10", got)
	}
}
