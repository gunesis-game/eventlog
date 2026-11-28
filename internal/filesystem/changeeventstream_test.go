package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// streamServer starts an HTTP/2 server standing in for the file-system
// Server on /events, answering with status and body, and returns a client
// of it. The client's own parsing is what these tests verify.
func streamServer(t *testing.T, status int, body string) *Client {
	t.Helper()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/events" || r.Header.Get("Accept") != "text/event-stream" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	server.Config.Protocols = unencryptedHTTP2()
	server.Start()
	client := NewClient(server.URL, "token")
	t.Cleanup(func() {
		client.Close()
		server.Close()
	})
	return client
}

// D-12: the client returns each change event in order, ignores comments and
// events of other kinds, joins multi-line data, and reports the end of the
// stream as io.EOF.
func TestChangeEventStreamParsesEvents(t *testing.T) {
	body := ": keep-alive comment\n\n" +
		"event: other\ndata: {\"path\":\"ignored\",\"size\":1}\n\n" +
		"event: change\ndata: {\"path\":\"devices/d1/manifest\",\n" +
		"data: \"size\":5}\n\n" +
		"event: change\r\ndata: {\"path\":\"devices/d1/segments/0001\",\"size\":0}\r\n\r\n"
	stream, err := streamServer(t, http.StatusOK, body).ChangeEvents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	for _, want := range []ChangeEvent{
		{Path: "devices/d1/manifest", Size: 5},
		{Path: "devices/d1/segments/0001", Size: 0},
	} {
		if got, err := stream.Next(); err != nil || got != want {
			t.Fatalf("change event = %+v, %v; want %+v", got, err, want)
		}
	}
	if got, err := stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("after the last event = %+v, %v; want io.EOF", got, err)
	}
}

// D-13: a change event with an invalid path, a negative size, or data that
// does not decode is an error, not an event.
func TestChangeEventStreamRejectsInvalidEvents(t *testing.T) {
	for name, data := range map[string]string{
		"escaping path": `{"path":"../outside","size":1}`,
		"absolute path": `{"path":"/devices/d1","size":1}`,
		"root path":     `{"path":"","size":1}`,
		"negative size": `{"path":"devices/d1/manifest","size":-1}`,
		"not JSON":      `not json`,
	} {
		t.Run(name, func(t *testing.T) {
			body := fmt.Sprintf("event: change\ndata: %s\n\n", data)
			stream, err := streamServer(t, http.StatusOK, body).ChangeEvents(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			if got, err := stream.Next(); err == nil {
				t.Fatalf("event = %+v, want an error", got)
			}
		})
	}
}

// D-13: a server answering 501 or 503 reports ErrChangeEventsUnavailable with
// its message; any other failure is an error that is not.
func TestChangeEventStreamStatuses(t *testing.T) {
	for _, status := range []int{http.StatusNotImplemented, http.StatusServiceUnavailable} {
		_, err := streamServer(t, status, "board switched off").ChangeEvents(context.Background())
		if !errors.Is(err, ErrChangeEventsUnavailable) || !strings.Contains(err.Error(), "board switched off") {
			t.Fatalf("status %d = %v, want ErrChangeEventsUnavailable with the message", status, err)
		}
	}
	_, err := streamServer(t, http.StatusInternalServerError, "broken").ChangeEvents(context.Background())
	if err == nil || errors.Is(err, ErrChangeEventsUnavailable) {
		t.Fatalf("status 500 = %v, want an error other than ErrChangeEventsUnavailable", err)
	}
}

// D-13: the OS backend has no change events, so its server reports
// ErrChangeEventsUnavailable; a request with the wrong token is refused.
func TestChangeEventsOnServer(t *testing.T) {
	client, _ := openClient(t)
	if _, err := client.ChangeEvents(context.Background()); !errors.Is(err, ErrChangeEventsUnavailable) {
		t.Fatalf("local change events = %v, want ErrChangeEventsUnavailable", err)
	}
	backend, err := NewOSBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server, err := Serve(backend)
	if err != nil {
		t.Fatal(err)
	}
	intruder := NewClient(server.URL(), "wrong")
	t.Cleanup(func() {
		intruder.Close()
		_ = server.Close()
	})
	_, err = intruder.ChangeEvents(context.Background())
	if err == nil || errors.Is(err, ErrChangeEventsUnavailable) || !strings.Contains(err.Error(), "401") {
		t.Fatalf("wrong token = %v, want a 401 error", err)
	}
}
