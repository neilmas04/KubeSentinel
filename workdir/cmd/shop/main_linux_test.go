package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckout(t *testing.T) {
	inv := &service{role: "inventory", uid: "abc", pod: "inventory-a"}
	server := httptest.NewServer(inv.routes())
	defer server.Close()
	order := &service{role: "order", url: server.URL + "/inventory"}
	check := func(s *service, method, path string, status int) string {
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, httptest.NewRequest(method, path, nil))
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
		return w.Body.String()
	}
	for _, s := range []*service{inv, order} {
		check(s, "GET", "/readyz", 200)
		check(s, "GET", "/healthz", 200)
		check(s, "POST", "/grow", 404)
	}
	check(inv, "POST", "/orders", 404)
	check(order, "GET", "/orders", 405)
	if !strings.Contains(check(order, "POST", "/orders", 201), "abc") {
		t.Fatal("missing upstream UID")
	}
	order.url = server.URL + "/missing"
	check(order, "POST", "/orders", 503)
	if order.success.Load() != 1 || order.failed.Load() != 1 {
		t.Fatal("counts")
	}

}
