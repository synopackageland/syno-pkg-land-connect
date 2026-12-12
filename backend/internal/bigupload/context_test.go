package bigupload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type callerKey struct{}

// The caller's request values (the proxy's verified client address) reach
// every DSM request: the session check and the upload, which runs after the
// create request has ended.
func TestForwardedRequestsKeepCallerValues(t *testing.T) {
	r := newRig(t, nil)
	r.srv.Close()
	seen := make(chan any, 4)
	inner := r.dsm.forward
	h := r.m.Handler(func(req *http.Request) (*http.Response, error) {
		seen <- req.Context().Value(callerKey{})
		return inner(req)
	})
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		h.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), callerKey{}, "203.0.113.7")))
	}))
	t.Cleanup(r.srv.Close)
	file := data(100)
	code, out := r.create("store", "k1", file, map[string]string{"X-Real-Ip": "198.51.100.66"})
	if code != 201 {
		t.Fatalf("create %d %v", code, out)
	}
	if c, o := r.put(out["id"].(string), 0, file); c != 200 {
		t.Fatalf("put %d %v", c, o)
	}
	if res := r.result(out["id"].(string)); res["state"] != "done" {
		t.Fatalf("result %v", res)
	}
	for i := 0; i < 2; i++ {
		if v := <-seen; v != "203.0.113.7" {
			t.Fatalf("DSM request %d lost the caller value: %v", i, v)
		}
	}
	if req := r.dsm.requests[0]; req.Header.Get("X-Real-Ip") != "" {
		t.Fatal("page header X-Real-Ip reached DSM")
	}
}
