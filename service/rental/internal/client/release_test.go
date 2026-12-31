package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Release wajib membawa release_id yang tetap sama saat diulang.
func TestReleaseID(t *testing.T) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		got = append(got, body)
	}))
	defer srv.Close()

	s := Services{EquipmentURL: srv.URL}
	for _, do := range []func(string, string, int) error{s.Reserve, s.Release, s.Release} {
		if err := do("k1", "a1", 2); err != nil {
			t.Fatal(err)
		}
	}
	if got[0]["release_id"] != nil || got[1]["release_id"] != "k1:a1:release" || got[2]["release_id"] != got[1]["release_id"] {
		t.Fatalf("release_id salah: %v", got)
	}
}
