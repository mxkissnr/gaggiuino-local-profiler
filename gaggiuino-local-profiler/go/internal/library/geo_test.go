package library

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newTestGeocoder(t *testing.T, handler http.HandlerFunc) (*Geocoder, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	_, repo, _ := newTestHandlers(t)
	g := &Geocoder{
		repo:        repo,
		http:        srv.Client(),
		apiURL:      srv.URL + "/search",
		lastRequest: time.Now().Add(-time.Hour), // no artificial wait on the first call
		assertHost:  func(context.Context, string) error { return nil },
	}
	return g, &calls
}

func TestGeocodeRegion_HitThenCached(t *testing.T) {
	g, calls := newTestGeocoder(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("q"); got != "Yirgacheffe, Ethiopia" {
			t.Errorf("query q = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"lat":"6.16","lon":"38.20","display_name":"Yirgacheffe"}]`))
	})

	loc, err := g.GeocodeRegion(context.Background(), "Yirgacheffe", "Ethiopia")
	if err != nil {
		t.Fatalf("GeocodeRegion: %v", err)
	}
	if loc == nil || loc.Lat != 6.16 || loc.Lon != 38.20 || loc.Label != "Yirgacheffe" {
		t.Fatalf("loc = %+v", loc)
	}

	// Second call for the same query must be served from the kv cache.
	loc2, err := g.GeocodeRegion(context.Background(), "Yirgacheffe", "Ethiopia")
	if err != nil {
		t.Fatalf("GeocodeRegion (cached): %v", err)
	}
	if loc2 == nil || *loc2 != *loc {
		t.Fatalf("cached loc = %+v, want %+v", loc2, loc)
	}
	if n := atomic.LoadInt32(calls); n != 1 {
		t.Fatalf("Nominatim called %d times, want 1 (second call must be cached)", n)
	}
}

func TestGeocodeRegion_MissIsCached(t *testing.T) {
	g, calls := newTestGeocoder(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	})

	loc, err := g.GeocodeRegion(context.Background(), "Nowhere", "")
	if err != nil {
		t.Fatalf("GeocodeRegion: %v", err)
	}
	if loc != nil {
		t.Fatalf("loc = %+v, want nil", loc)
	}
	// A cached miss must not re-query.
	if _, err := g.GeocodeRegion(context.Background(), "Nowhere", ""); err != nil {
		t.Fatalf("GeocodeRegion (cached miss): %v", err)
	}
	if n := atomic.LoadInt32(calls); n != 1 {
		t.Fatalf("Nominatim called %d times, want 1 (miss must be cached)", n)
	}
}

func TestGeocodeBean_WritesLocation(t *testing.T) {
	g, _ := newTestGeocoder(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"lat":"6.16","lon":"38.20"}]`))
	})

	lib, err := g.repo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = append(lib.Beans, Entity{"id": int64(1001), "name": "Yirg", "region": "Yirgacheffe", "origin": "ET"})
	if err := g.repo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}

	g.GeocodeBean(context.Background(), 1001)

	// Re-read goes through JSON round-trip, so location comes back as a map.
	fresh, _ := g.repo.GetLibrary()
	loc, ok := fresh.Beans[0]["location"].(map[string]any)
	if !ok {
		t.Fatalf("bean location = %#v, want a map", fresh.Beans[0]["location"])
	}
	if lat, _ := loc["lat"].(float64); lat != 6.16 {
		t.Fatalf("bean location lat = %v, want 6.16", loc["lat"])
	}
}

// TestGeocodeBean_ReportsStoredChange guards #1580: GeocodeBean's bool is what
// main.go uses to decide whether to publish a `library` data-changed event, so
// it must be true only when a non-nil location was committed.
func TestGeocodeBean_ReportsStoredChange(t *testing.T) {
	hit, _ := newTestGeocoder(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"lat":"6.16","lon":"38.20"}]`))
	})
	lib, err := hit.repo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = append(lib.Beans, Entity{"id": int64(2001), "name": "Yirg", "region": "Yirgacheffe", "origin": "ET"})
	if err := hit.repo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	if !hit.GeocodeBean(context.Background(), 2001) {
		t.Fatal("GeocodeBean stored coordinates but reported false")
	}

	// A bean that no longer exists cannot have coordinates stored.
	if hit.GeocodeBean(context.Background(), 999999) {
		t.Fatal("GeocodeBean for a missing bean reported a stored change")
	}

	// A Nominatim miss stores nil, not coordinates — must report false.
	miss, _ := newTestGeocoder(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	})
	lib, err = miss.repo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = append(lib.Beans, Entity{"id": int64(2002), "name": "Nowhere", "region": "Nowhere-At-All", "origin": "ET"})
	if err := miss.repo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	if miss.GeocodeBean(context.Background(), 2002) {
		t.Fatal("a geocode miss reported a stored change")
	}
}

func TestCountryNameForCode(t *testing.T) {
	if got := countryNameForCode("ET"); got != "Ethiopia" {
		t.Errorf("countryNameForCode(ET) = %q", got)
	}
	if got := countryNameForCode("zz"); got != "" {
		t.Errorf("countryNameForCode(zz) = %q, want empty", got)
	}
}

// TestGeocodeRegion_UserAgentCarriesBuildVersion: the User-Agent sent to
// Nominatim carries the version NewGeocoder was built with (#1727), not a
// hard-coded one that lags behind releases.
func TestGeocodeRegion_UserAgentCarriesBuildVersion(t *testing.T) {
	var gotUA string
	g, _ := newTestGeocoder(t, func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	})
	g.userAgent = NewGeocoder(g.repo, "9.8.7").userAgent

	if _, err := g.GeocodeRegion(context.Background(), "Huila", "Colombia"); err != nil {
		t.Fatalf("GeocodeRegion: %v", err)
	}
	want := "GLP/9.8.7 (https://github.com/mxkissnr/gaggiuino-local-profiler)"
	if gotUA != want {
		t.Fatalf("User-Agent = %q, want %q", gotUA, want)
	}
}

// The country is part of the lookup, and a bean whose lookup failed gets
// another one with its next save.
func TestUpdateBean_LooksTheRegionUpAgain(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	type call struct{ region, origin string }
	calls := make(chan call, 4)
	GeocodeHook = func(_ int64, region, origin string) { calls <- call{region, origin} }
	t.Cleanup(func() { GeocodeHook = nil })
	next := func(what string) call {
		select {
		case c := <-calls:
			return c
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: no lookup", what)
			return call{}
		}
	}

	bean, err := CreateBean(repo, t.TempDir(), Entity{"name": "A", "region": "Huila", "origin": "CO"})
	if err != nil {
		t.Fatalf("CreateBean: %v", err)
	}
	next("create")
	id, _ := idOf(bean, "id")
	update := func(body Entity) Entity {
		t.Helper()
		got, _, err := UpdateBean(repo, id, body, nil)
		if err != nil {
			t.Fatalf("UpdateBean: %v", err)
		}
		return got
	}

	update(Entity{"notes": "x"})
	next("save without a location")

	if err := repo.Update(func(lib *Library) error {
		lib.Beans[findEntityIndex(lib.Beans, id)]["location"] = &Location{Lat: 1, Lon: 2}
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := update(Entity{"notes": "y"}); got["location"] == nil {
		t.Fatal("an unrelated change dropped the location")
	}
	if got := update(Entity{"origin": "PE"}); got["location"] != nil {
		t.Error("the old country's location is kept")
	}
	if c := next("country change"); c.origin != "PE" {
		t.Errorf("lookup = %+v, want PE", c)
	}
	if len(calls) != 0 {
		t.Error("a bean with a location was looked up again")
	}
}
