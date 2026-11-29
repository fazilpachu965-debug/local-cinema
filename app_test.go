package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestScanFolderBuildsMovieEntriesAndUsesLocalArtwork(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"A Quiet Film (2024) - 1080p.mp4":                       "root movie",
		"Ocean Story (2022) [720p]/movie.mkv":                   "nested movie",
		"Ocean Story (2022) [720p]/alternate-cut.mp4":           "alternate",
		"Ocean Story (2022) [720p]/poster.jpg":                  "artwork",
		"not-a-movie.txt":                                       "ignore",
		"nested subfolder/Another Film (2018)/another-film.mp4": "another",
	} {
		fullPath := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app := NewApp()
	if err := app.scanFolder(root); err != nil {
		t.Fatal(err)
	}
	movies := app.ListMovies()
	if len(movies) != 3 {
		t.Fatalf("got %d movies, want 3", len(movies))
	}
	if movies[0].Title != "A Quiet Film" || movies[0].Year != "2024" || movies[0].Quality != "1080P" {
		t.Errorf("unexpected root movie metadata: %+v", movies[0])
	}
	var ocean *Movie
	for i := range movies {
		if movies[i].Title == "Ocean Story" {
			ocean = &movies[i]
		}
	}
	if ocean == nil {
		t.Fatal("nested movie was not discovered")
	}
	if ocean.Year != "2022" || ocean.Quality != "720P" || ocean.PosterURL == "" {
		t.Errorf("unexpected nested movie metadata: %+v", *ocean)
	}
	if ocean.FileName != "alternate-cut.mp4" && ocean.FileName != "movie.mkv" {
		t.Errorf("unexpected selected video: %q", ocean.FileName)
	}
}

func TestServeMediaSupportsRangeRequests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "film.mp4")
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{movies: []Movie{{ID: "film-id", mediaPath: path}}}
	request := httptest.NewRequest(http.MethodGet, "/media/film-id", nil)
	request.Header.Set("Range", "bytes=1-3")
	response := httptest.NewRecorder()

	app.serveMedia(response, request)

	if response.Code != http.StatusPartialContent {
		t.Fatalf("got HTTP %d, want %d", response.Code, http.StatusPartialContent)
	}
	if response.Body.String() != "ell" {
		t.Errorf("got range body %q, want %q", response.Body.String(), "ell")
	}
}

func TestMovieNameUsesReleaseYearWithoutLosingNumericTitles(t *testing.T) {
	tests := []struct {
		path, root, title, year string
	}{
		{"/library/1941 (1979)/1941.1979.1080p.mp4", "/library", "1941", "1979"},
		{"/library/The.Insider.1999.720p.mp4", "/library", "The Insider", "1999"},
		{"/library/www.5MovieRulz.group - Anbil Avan (2026) Tamil HQ HDRip - 1080p.mkv", "/library", "Anbil Avan", "2026"},
		{"/library/Jurassic World Rebirth (2025) HQ/movie.mkv", "/library", "Jurassic World Rebirth", "2025"},
		{"/library/Moving Season 1 S01/Moving.S01E01.mkv", "/library", "Moving", ""},
	}
	for _, test := range tests {
		title, year := movieName(test.path, test.root)
		if title != test.title || year != test.year {
			t.Errorf("movieName(%q) = (%q, %q), want (%q, %q)", test.path, title, year, test.title, test.year)
		}
	}
}

func TestPlayInMPVRejectsUnknownMovie(t *testing.T) {
	app := NewApp()
	if _, err := app.PlayInMPV("missing-movie"); err == nil {
		t.Fatal("PlayInMPV succeeded for a missing movie")
	}
}

func TestScanFolderExposesInvalidFolderError(t *testing.T) {
	app := NewApp()
	err := app.scanFolder(filepath.Join(t.TempDir(), "missing"))
	if err == nil {
		t.Fatal("scanFolder succeeded for a missing folder")
	}
	if app.StartupError() == "" {
		t.Fatal("scan error was not exposed to the UI")
	}
}

func TestScanFolderSkipsUnreadableLostFoundDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "A Film.mp4"), []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	lostFound := filepath.Join(root, "lost+found")
	if err := os.Mkdir(lostFound, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(lostFound, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(lostFound, 0o700)

	app := NewApp()
	if err := app.scanFolder(root); err != nil {
		t.Fatalf("scanFolder returned an error for lost+found: %v", err)
	}
	if movies := app.ListMovies(); len(movies) != 1 || movies[0].Title != "A Film" {
		t.Fatalf("got movies %+v, want A Film", movies)
	}
}

func TestScanFolderIgnoresTorrentSiteLogosAsArtwork(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"A Film.mp4":     "video",
		"www.YTS.MX.jpg": "site logo",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app := NewApp()
	if err := app.scanFolder(root); err != nil {
		t.Fatal(err)
	}
	movies := app.ListMovies()
	if len(movies) != 1 {
		t.Fatalf("got %d movies, want 1", len(movies))
	}
	if movies[0].PosterURL != "" {
		t.Fatalf("torrent site logo was used as movie artwork: %q", movies[0].PosterURL)
	}
}
