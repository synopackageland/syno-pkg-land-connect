package relay

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The Workers relay has no verified client address, so every client-supplied
// address header is dropped before the request reaches the local proxy.
func TestRelayDropsClientSuppliedAddresses(t *testing.T) {
	seen := make(chan http.Header, 1)
	c, _, _ := fixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Clone()
		w.Write([]byte("ok"))
	}))
	forged := [][2]string{{"X-Forwarded-For", "203.0.113.9"}, {"X-Real-Ip", "203.0.113.9"}, {"Cf-Connecting-Ip", "203.0.113.9"},
		{"True-Client-Ip", "203.0.113.9"}, {"Forwarded", "for=203.0.113.9"}, {"X-Keep", "1"}}
	start(t, c, 1, openMessage{Method: "GET", Path: "/", Headers: forged})
	kind, _, p := receive(t, c)
	var head headMessage
	if kind != headFrame || json.Unmarshal(p, &head) != nil || head.Status != 200 {
		t.Fatal("missing HEAD")
	}
	h := <-seen
	for _, k := range []string{"X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip", "Forwarded"} {
		if v := h.Values(k); len(v) != 0 {
			t.Errorf("%s reached the proxy: %v", k, v)
		}
	}
	if h.Get("X-Keep") != "1" {
		t.Error("ordinary header lost")
	}
}
