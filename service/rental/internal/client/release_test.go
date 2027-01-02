package client

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"service-rental/internal/domain"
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

// Stok yang tidak pernah dipesan dianggap sudah kembali; 404 lain tetap gagal.
func TestReleaseNotFound(t *testing.T) {
	s := Services{EquipmentURL: fake(t, 404, `{"error":"tidak ada reservasi"}`)}
	if err := s.Release("k1", "a1", 1); err != nil {
		t.Fatal(err)
	}
	s = Services{EquipmentURL: fake(t, 404, `404 page not found`)}
	if err := s.Release("k1", "a1", 1); err == nil {
		t.Fatal("harusnya error")
	}
}

// Alat yang tidak ada dibedakan dari alamat layanan yang salah.
func TestReserveNotFound(t *testing.T) {
	s := Services{EquipmentURL: fake(t, 404, `{"error":"alat tidak ditemukan"}`)}
	if err := s.Reserve("k1", "a1", 1); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
	s = Services{EquipmentURL: fake(t, 404, `404 page not found`)}
	if err := s.Reserve("k1", "a1", 1); !errors.Is(err, domain.ErrUpstream) {
		t.Fatal(err)
	}
}
