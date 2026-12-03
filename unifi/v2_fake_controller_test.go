package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ubiquiti-community/go-unifi/unifi"
)

// v2FakeController serves v2 collections (qos-rules, content-filtering, ...)
// for site "default" from memory: GET lists, POST creates (on the collection
// or on <collection>/create), PUT replaces and DELETE removes by id, answering
// 404 for an unknown id. New qos-rules get an index, as the controller assigns
// one.
type v2FakeController struct {
	mu     sync.Mutex
	items  map[string][]map[string]any
	nextID int
	// fail makes every request with this method answer HTTP 400.
	fail map[string]bool
	// bodies records the last request body per method.
	bodies map[string]map[string]any
	// networks answers the REST networkconf GET by the ID a request asks
	// for. Network 11 still answers a network's old ObjectID, with the
	// network under its new UUID.
	networks map[string]map[string]any
}

// v2NestedCollections are the collections whose path has more than one
// segment.
var v2NestedCollections = map[string]bool{"firewall/zone": true}

func newV2FakeController(t *testing.T) (*Client, *v2FakeController) {
	t.Helper()
	f := &v2FakeController{
		items:    map[string][]map[string]any{},
		fail:     map[string]bool{},
		bodies:   map[string]map[string]any{},
		networks: map[string]map[string]any{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/manage", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "unifises", Value: "fake-session", Path: "/"})
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[]}`))
	})
	mux.HandleFunc("/v2/api/site/default/", f.serve(t))
	mux.HandleFunc(
		"/api/s/default/rest/networkconf/",
		func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			n, ok := f.networks[strings.TrimPrefix(r.URL.Path, "/api/s/default/rest/networkconf/")]
			data := []any{}
			if ok {
				data = append(data, n)
			}
			_ = json.NewEncoder(w).
				Encode(map[string]any{"meta": map[string]any{"rc": "ok"}, "data": data})
		},
	)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	apiClient, err := unifi.New(context.Background(), &unifi.Config{
		BaseURL: srv.URL, Username: "admin", Password: "admin",
	})
	if err != nil {
		t.Fatalf("creating client against fake controller: %v", err)
	}
	return &Client{ApiClient: apiClient, Site: "default"}, f
}

func (f *v2FakeController) serve(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.fail[r.Method] {
			http.Error(w, `{"code":"api.err.Invalid"}`, http.StatusBadRequest)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/v2/api/site/default/")
		coll, id, _ := strings.Cut(rest, "/")
		// A WireGuard server's peers live under wireguard/<network>/users.
		if parts := strings.SplitN(rest, "/", 4); parts[0] == "wireguard" && len(parts) >= 3 {
			coll, id = strings.Join(parts[:3], "/"), ""
			if len(parts) == 4 {
				id = parts[3]
			}
		}
		for nested := range v2NestedCollections {
			if after, ok := strings.CutPrefix(
				rest,
				nested,
			); ok &&
				(after == "" || after[0] == '/') {
				coll, id = nested, strings.TrimPrefix(after, "/")
			}
		}
		var body map[string]any
		if b, _ := io.ReadAll(r.Body); len(b) > 0 && string(b) != "{}" {
			if err := json.Unmarshal(b, &body); err != nil {
				t.Errorf("%s body is not a JSON object: %v", r.Method, err)
			}
			f.bodies[r.Method] = body
		}

		switch {
		case r.Method == http.MethodGet && id == "":
			list := f.items[coll]
			if list == nil {
				list = []map[string]any{}
			}
			_ = json.NewEncoder(w).Encode(list)
		case r.Method == http.MethodPost && (id == "" || id == "create"):
			f.nextID++
			body["_id"] = fmt.Sprintf("fake%020d", f.nextID)
			if coll == "qos-rules" {
				body["index"] = 10000 + f.nextID
			}
			f.items[coll] = append(f.items[coll], body)
			_ = json.NewEncoder(w).Encode(body)
		case (r.Method == http.MethodPut || r.Method == http.MethodDelete) && id != "":
			for i, it := range f.items[coll] {
				if it["_id"] != id {
					continue
				}
				if r.Method == http.MethodDelete {
					f.items[coll] = append(f.items[coll][:i], f.items[coll][i+1:]...)
					w.WriteHeader(http.StatusOK)
					return
				}
				body["_id"] = id
				if idx, ok := it["index"]; ok {
					body["index"] = idx
				}
				f.items[coll][i] = body
				_ = json.NewEncoder(w).Encode(body)
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}
}

// remove deletes an item behind the provider's back.
func (f *v2FakeController) remove(coll, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, it := range f.items[coll] {
		if it["_id"] == id {
			f.items[coll] = append(f.items[coll][:i], f.items[coll][i+1:]...)
			return
		}
	}
}

func (f *v2FakeController) count(coll string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.items[coll])
}
