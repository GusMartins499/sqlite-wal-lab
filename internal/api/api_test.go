package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/GusMartins499/sqlite-wal-lab/internal/store"
)

func newServer(t *testing.T, journalMode string) *httptest.Server {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "app.db"), journalMode, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewServer(New(s))
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, method, url string, body any, out any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode
}

func TestCRUDRoundTripInBothJournalModes(t *testing.T) {
	for _, mode := range []string{"wal", "delete"} {
		t.Run(mode, func(t *testing.T) {
			srv := newServer(t, mode)

			var created store.Product
			if code := do(t, "POST", srv.URL+"/products", store.Product{Name: "mug", PriceCents: 1500, Stock: 3}, &created); code != http.StatusCreated {
				t.Fatalf("create: status %d", code)
			}

			var got store.Product
			url := srv.URL + "/products/" + itoa(created.ID)
			if code := do(t, "GET", url, nil, &got); code != http.StatusOK || got.Name != "mug" {
				t.Fatalf("get: status %d, product %+v", code, got)
			}

			if code := do(t, "PUT", url, store.Product{Name: "big mug", PriceCents: 2000, Stock: 1}, nil); code != http.StatusOK {
				t.Fatalf("update: status %d", code)
			}
			do(t, "GET", url, nil, &got)
			if got.Name != "big mug" {
				t.Fatalf("update not persisted: %+v", got)
			}

			var list []store.Product
			if code := do(t, "GET", srv.URL+"/products?limit=10", nil, &list); code != http.StatusOK || len(list) != 1 {
				t.Fatalf("list: status %d, %d items", code, len(list))
			}

			if code := do(t, "DELETE", url, nil, nil); code != http.StatusNoContent {
				t.Fatalf("delete: status %d", code)
			}
			if code := do(t, "GET", url, nil, nil); code != http.StatusNotFound {
				t.Fatalf("get after delete: status %d", code)
			}

			var st store.Stats
			do(t, "GET", srv.URL+"/stats", nil, &st)
			if st.JournalMode != mode || st.Synchronous != "normal" || st.Rows != 0 {
				t.Fatalf("stats: %+v", st)
			}
		})
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
