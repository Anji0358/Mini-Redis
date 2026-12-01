package server

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"example.com/mini-redis/internal/store"
)

func TestHandleCommandPing(t *testing.T) {
	var buf1 bytes.Buffer
	var buf2 bytes.Buffer
	var buf3 bytes.Buffer

	args := []string{"PING"}
	store := store.NewStore()
	err := handleCommand(&buf1, store, args)
	get := buf1.String()
	if err != nil || get != "+PONG\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}

	args = []string{"ping", "hello"}
	err = handleCommand(&buf2, store, args)
	get = buf2.String()
	if err != nil || get != "$5\r\nhello\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}

	args = []string{"PING", "a", "b"}
	err = handleCommand(&buf3, store, args)
	get = buf3.String()
	if err != nil || get != "-ERR wrong number of arguments\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}
}

func TestHandleCommandSetThenGet(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	args := []string{"SET", "name", "alice"}
	err := handleCommand(&buf, store, args)
	get := buf.String()

	if err != nil || get != "+OK\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}

	buf.Reset()
	args = []string{"GET", "name"}
	err = handleCommand(&buf, store, args)
	get = buf.String()
	if err != nil || get != "$5\r\nalice\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}

}

func TestHandleCommandGetMissingKey(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	args := []string{"GET", "missing"}
	err := handleCommand(&buf, store, args)
	get := buf.String()
	if err != nil || get != "$-1\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}
}

func TestHandleCommandDelCountsDeletedKeys(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	store.Set("a", "apple")
	store.Set("b", "banana")
	args := []string{"DEL", "a", "missing", "a", "b"}
	err := handleCommand(&buf, store, args)
	get := buf.String()
	if err != nil || get != ":2\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}

	get, ok := store.Get("a")
	if ok {
		t.Errorf("ok %t,get %q", ok, get)
	}

	get, ok = store.Get("b")
	if ok {
		t.Errorf("ok %t,get %q", ok, get)
	}
}

func TestHandleCommandDelRequiresKey(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	args := []string{"DEL"}
	err := handleCommand(&buf, store, args)
	want := "-ERR wrong number of arguments\r\n"
	if got := buf.String(); err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
}

func TestHandleCommandDelRejectsOversizedKeyWithoutDeleting(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	store.Set("a", "apple")
	const oneKiB = 1 << 10
	oversizedKey := strings.Repeat("x", oneKiB+1)
	args := []string{"DEL", "a", oversizedKey}
	err := handleCommand(&buf, store, args)
	want := "-ERR key or value too large\r\n"
	if got := buf.String(); err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
	get, ok := store.Get("a")
	if !ok || get != "apple" {
		t.Errorf("ok %t,get %q", ok, get)
	}
}

func TestHandleCommandTTLWithoutExpiration(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	store.Set("a", "apple")
	args := []string{"TTL", "a"}
	err := handleCommand(&buf, store, args)
	want := ":-1\r\n"
	if got := buf.String(); err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
}

func TestHandleCommandTTLMissingKey(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	args := []string{"TTL", "missing"}
	err := handleCommand(&buf, store, args)
	want := ":-2\r\n"
	if got := buf.String(); err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
}

func TestHandleCommandTTLRequiresOneKey(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	args := []string{"TTL"}
	err := handleCommand(&buf, store, args)
	want := "-ERR wrong number of arguments\r\n"
	if got := buf.String(); err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}

	buf.Reset()
	args = []string{"TTL", "a", "b"}
	err = handleCommand(&buf, store, args)
	if got := buf.String(); err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
}

func TestHandleCommandTTLRejectsOversizedKey(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	const oneKiB = 1 << 10
	oversizedKey := strings.Repeat("x", oneKiB+1)
	args := []string{"TTL", oversizedKey}
	err := handleCommand(&buf, store, args)
	want := "-ERR key or value too large\r\n"
	if got := buf.String(); err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
}

func TestHandleCommandExpireSetsExpiration(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	store.Set("a", "apple")
	args := []string{"EXPIRE", "a", "60"}
	err := handleCommand(&buf, store, args)
	got := buf.String()
	want := ":1\r\n"
	if err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
	if ttl := store.TTL("a"); ttl < 59 || ttl > 60 {
		t.Errorf("TTL(a) = %d, want 59 or 60", ttl)
	}
}

func TestHandleCommandExpireMissingKey(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	args := []string{"EXPIRE", "missing", "60"}
	err := handleCommand(&buf, store, args)
	got := buf.String()
	want := ":0\r\n"
	if err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
}

func TestHandleCommandExpireDeletesImmediately(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	store.Set("a", "apple")
	store.Set("b", "banana")

	args := []string{"EXPIRE", "a", "0"}
	err := handleCommand(&buf, store, args)
	got := buf.String()
	want := ":1\r\n"
	if err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}

	get, ok := store.Get("a")
	if ok || get == "apple" {
		t.Errorf("ok %t,get %q", ok, get)
	}

	buf.Reset()
	args = []string{"EXPIRE", "b", "-1"}
	err = handleCommand(&buf, store, args)
	got = buf.String()
	if err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}

	get, ok = store.Get("b")
	if ok || get == "banana" {
		t.Errorf("ok %t,get %q", ok, get)
	}
}

func TestHandleCommandExpireRejectsInvalidTime(t *testing.T) {
	var buf bytes.Buffer
	store := store.NewStore()
	store.Set("a", "apple")
	args := []string{"EXPIRE", "a", "abc"}
	err := handleCommand(&buf, store, args)
	got := buf.String()
	want := "-ERR invalid expire time\r\n"
	if err != nil || got != want {
		t.Errorf("response = %q, want %q, write error = %v", got, want, err)
	}
	if ttl := store.TTL("a"); ttl != -1 {
		t.Errorf("TTL(a) = %d, want -1", ttl)
	}
}

// func TestHandleConnectionRespondsToPing(t *testing.T) {
// 	//1.　通信環境の準備
// 	server, client := net.Pipe()
// 	defer client.Close()
// 	defer server.Close()
// 	deadline := time.Now().Add(1 * time.Second)
// 	if err := client.SetDeadline(deadline); err != nil {
// 		t.Fatalf("failed to set deadline: %v", err)
// 	}
// 	if err := server.SetDeadline(deadline); err != nil {
// 		t.Fatalf("Failed to set deadline: %v", err)
// 	}

// 	//2 clientからserverへデータを送信
// 	errCh := make(chan error, 1)
// 	go func() {
// 		buf := make([]byte, 5)
// 		_, err := io.ReadFull(server, buf)
// 		errCh <- err
// 		if err != nil {
// 			return
// 		}
// 		str := string(buf)

// 		if str != "hello" {
// 			errCh <- fmt.Errorf("unexpected request: %q", str)
// 			return
// 		}

// 		_, err = io.WriteString(server, "world")
// 		errCh <- err
// 	}()
// 	request := "hello"
// 	_, err := io.WriteString(client, request)
// 	if err != nil {
// 		t.Fatalf("failed to write request: %v", err)
// 	}

// 	want := "world"
// 	buf := make([]byte, len(want))

// 	_, err = io.ReadFull(client, buf)
// 	if err != nil {
// 		t.Fatalf("failed to read response: %v", err)
// 	}

// 	got := string(buf)
// 	if got != want {
// 		t.Errorf("got %q,want %q", got, want)
// 	}

// 	gotErr := errCh

// 	if gotErr != nil {
// 		t.Fatalf("server error: %v", gotErr)
// 	}
// }

func TestHandleConnectionRespondsToPing(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	defer server.Close()

	deadline := time.Now().Add(1 * time.Second)
	if err := client.SetDeadline(deadline); err != nil {
		t.Fatalf("failed to set deadline: %v", err)
	}
	if err := server.SetDeadline(deadline); err != nil {
		t.Fatalf("Failed to set deadline: %v", err)
	}

	db := store.NewStore()
	errCh := make(chan error, 1)
	go func() {
		err := handleConnection(server, db)
		errCh <- err
		if err != nil {
			t.Fatalf("err: %v", err)
		}
	}()

	request := "*1\r\n$4\r\nPING\r\n"
	_, err := io.WriteString(client, request)
	if err != nil {
		t.Fatalf("failed to write request: %v", err)
	}

	want := "+PONG\r\n"
	buf := make([]byte, len(want))

	_, err = io.ReadFull(client, buf)
	if err != nil {
		t.Fatalf("failed to read response: %v", err)
	}

	got := string(buf)
	if got != want {
		t.Errorf("got %q,want %q", got, want)
	}

	gotErr := <-errCh

	if gotErr != nil {
		t.Fatalf("server error: %v", gotErr)
	}
}
