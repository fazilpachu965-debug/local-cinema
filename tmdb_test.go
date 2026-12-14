package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLookupTMDBMatchesTitleAndYearAndReturnsArtwork(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/movie" {
			t.Errorf("got path %q, want /search/movie", r.URL.Path)
		}
		if r.URL.Query().Get("query") != "A.Film!" {
			t.Errorf("unexpected TMDB search query: %v", r.URL.Query())
		}
		if _, includesYear := r.URL.Query()["year"]; includesYear {
			t.Errorf("search was unexpectedly restricted by year: %v", r.URL.Query())
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected Authorization header %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[
			{"title":"A Film","original_title":"A Film","release_date":"2020-01-01","overview":"Further away"},
			{"title":"A Film","original_title":"A Film","release_date":"2024-03-04","overview":"A quiet drama","poster_path":"/poster.jpg","backdrop_path":"/backdrop.jpg"}
		]}`))
	}))
	defer server.Close()

	metadata, found, err := lookupTMDB(context.Background(), server.Client(), server.URL, "test-token", Movie{
		Title: "A.Film!",
		Year:  "2023",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected a matching movie")
	}
	if metadata.Overview != "A quiet drama" || metadata.Year != "2024" {
		t.Errorf("unexpected metadata: %+v", metadata)
	}
	if metadata.PosterURL != "https://image.tmdb.org/t/p/w500/poster.jpg" {
		t.Errorf("unexpected poster URL %q", metadata.PosterURL)
	}
	if metadata.BackdropURL != "https://image.tmdb.org/t/p/w1280/backdrop.jpg" {
		t.Errorf("unexpected backdrop URL %q", metadata.BackdropURL)
	}
}

func TestLookupTMDBDoesNotMatchDifferentTitles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"title":"Different Film","original_title":"Different Film","release_date":"2022-01-01"}]}`))
	}))
	defer server.Close()

	_, found, err := lookupTMDB(context.Background(), server.Client(), server.URL, "test-token", Movie{
		Title: "A Film",
		Year:  "2022",
	})
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("unexpected title match")
	}
}

func TestLookupTMDBReportsDetailsErrorsAndAcceptsBearerToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected Authorization header %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/movie":
			_, _ = w.Write([]byte(`{"results":[{"id":42,"title":"A Film","original_title":"A Film","release_date":"2022-03-04","overview":"A quiet drama","poster_path":"/poster.jpg"}]}`))
		case "/movie/42":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status_message":"Read access token is invalid"}`))
		default:
			t.Errorf("unexpected TMDB path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	metadata, found, err := lookupTMDB(context.Background(), server.Client(), server.URL, "Bearer test-token", Movie{
		Title: "A Film",
		Year:  "2022",
	})
	if !found || err == nil {
		t.Fatalf("expected a matching movie and a details error; found=%v err=%v", found, err)
	}
	if !strings.Contains(err.Error(), "HTTP 401") || !strings.Contains(err.Error(), "Read access token is invalid") {
		t.Fatalf("details error did not include TMDB response: %v", err)
	}
	if metadata.Overview != "A quiet drama" || metadata.PosterURL == "" {
		t.Fatalf("expected search metadata to be retained: %+v", metadata)
	}
}

func TestLookupTMDBFallsBackToTVSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, includesYear := r.URL.Query()["year"]; includesYear {
			t.Errorf("search was unexpectedly restricted by year: %v", r.URL.Query())
		}
		switch r.URL.Path {
		case "/search/movie":
			_, _ = w.Write([]byte(`{"results":[]}`))
		case "/search/tv":
			if r.URL.Query().Get("query") != "Moving" {
				t.Errorf("unexpected TV search query: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"results":[{"name":"Moving","original_name":"Moving","first_air_date":"2023-02-05","overview":"A superpowered family","poster_path":"/moving.jpg"}]}`))
		default:
			t.Errorf("unexpected TMDB search path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	metadata, found, err := lookupTMDB(context.Background(), server.Client(), server.URL, "test-token", Movie{
		Title: "Moving",
		Year:  "2023",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found || metadata.Title != "Moving" || metadata.Year != "2023" {
		t.Fatalf("unexpected TV metadata result: found=%v metadata=%+v", found, metadata)
	}
	if metadata.Overview != "A superpowered family" {
		t.Errorf("unexpected TV overview %q", metadata.Overview)
	}
}

func TestRefreshMetadataRequiresReadAccessToken(t *testing.T) {
	t.Setenv("TMDB_READ_ACCESS_TOKEN", "")
	app := NewApp()
	_, err := app.RefreshMetadata()
	if err == nil {
		t.Fatal("RefreshMetadata succeeded without a TMDB token")
	}
}

func TestSetTMDBTokenNormalizesBearerPrefixAndRequiresValue(t *testing.T) {
	app := NewApp()
	if err := app.SetTMDBToken("  Bearer pasted-token  "); err != nil {
		t.Fatal(err)
	}
	if app.tmdbToken != "pasted-token" || !app.HasTMDBToken() {
		t.Fatalf("token was not normalized and stored in memory: %q", app.tmdbToken)
	}
	if err := app.SetTMDBToken("  "); err == nil {
		t.Fatal("SetTMDBToken accepted an empty value")
	}
	if app.tmdbToken != "pasted-token" {
		t.Fatalf("empty token replaced the current token: %q", app.tmdbToken)
	}
}

func TestRefreshMetadataCachesResultsAndUpdatesMovies(t *testing.T) {
	t.Setenv("TMDB_READ_ACCESS_TOKEN", "test-token")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":"A Film","original_title":"A Film","release_date":"2022-03-04","overview":"A quiet drama","poster_path":"/poster.jpg"}]}`))
	}))
	defer server.Close()

	app := NewApp()
	app.tmdbAPIURL = server.URL
	app.movies = []Movie{{ID: "film-id", Title: "A Film", Year: "2022"}}
	result, err := app.RefreshMetadata()
	if err != nil {
		t.Fatal(err)
	}
	if result.Updated != 1 || result.Unmatched != 0 {
		t.Fatalf("unexpected refresh counts: %+v", result)
	}
	if len(result.Movies) != 1 || result.Movies[0].Overview != "A quiet drama" {
		t.Fatalf("metadata was not applied to movie: %+v", result.Movies)
	}
	if result.Movies[0].PosterURL != "https://image.tmdb.org/t/p/w500/poster.jpg" {
		t.Fatalf("unexpected movie poster URL %q", result.Movies[0].PosterURL)
	}
	cachePath, err := app.metadataPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Clean(cachePath)); err != nil {
		t.Fatalf("metadata cache was not written: %v", err)
	}
}

func TestLookupTMDBPeopleReturnsGenresCastAndCrew(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/movie/42":
			_, _ = w.Write([]byte(`{"genres":[{"id":18,"name":"Drama"},{"id":53,"name":"Thriller"}]}`))
		case "/movie/42/credits":
			_, _ = w.Write([]byte(`{"cast":[{"id":1,"name":"Alice"},{"id":2,"name":"Bob"}],"crew":[{"id":3,"name":"Carol","job":"Director"},{"id":4,"name":"Dave","job":"Writer"}]}`))
		default:
			t.Errorf("unexpected TMDB people path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	genres, cast, crew, err := lookupTMDBPeople(context.Background(), server.Client(), server.URL, "test-token", 42, "movie")
	if err != nil {
		t.Fatal(err)
	}
	if len(genres) != 2 || genres[0] != "Drama" || genres[1] != "Thriller" {
		t.Fatalf("unexpected genres: %v", genres)
	}
	if len(cast) != 2 || cast[0] != "Alice" || cast[1] != "Bob" {
		t.Fatalf("unexpected cast: %v", cast)
	}
	if len(crew) != 2 || crew[0] != "Carol" || crew[1] != "Dave" {
		t.Fatalf("unexpected crew: %v", crew)
	}
}
