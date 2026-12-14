package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	tmdbAPIURL   = "https://api.themoviedb.org/3"
	tmdbImageURL = "https://image.tmdb.org/t/p"
)

type movieMetadata struct {
	Title       string   `json:"title"`
	Year        string   `json:"year"`
	Overview    string   `json:"overview"`
	PosterURL   string   `json:"posterUrl"`
	BackdropURL string   `json:"backdropUrl"`
	Genres      []string `json:"genres"`
	Cast        []string `json:"cast"`
	Crew        []string `json:"crew"`
}

type MetadataRefreshResult struct {
	Movies    []Movie `json:"movies"`
	Updated   int     `json:"updated"`
	Unmatched int     `json:"unmatched"`
}

type tmdbSearchMovie struct {
	ID             int64  `json:"id"`
	Title          string `json:"title"`
	OriginalName   string `json:"original_title"`
	Name           string `json:"name"`
	OriginalTVName string `json:"original_name"`
	Overview       string `json:"overview"`
	ReleaseDate    string `json:"release_date"`
	FirstAirDate   string `json:"first_air_date"`
	PosterPath     string `json:"poster_path"`
	BackdropPath   string `json:"backdrop_path"`
}

type tmdbSearchResponse struct {
	Results []tmdbSearchMovie `json:"results"`
}

type tmdbNamed struct {
	ID   int64       `json:"id"`
	Name string      `json:"name"`
	Job  string      `json:"job"`
	Jobs []tmdbNamed `json:"jobs"`
}

type tmdbDetails struct {
	Genres []tmdbNamed `json:"genres"`
	Cast   []tmdbNamed `json:"cast"`
	Crew   []tmdbNamed `json:"crew"`
}

func (a *App) HasTMDBToken() bool {
	return normalizeTMDBToken(a.tmdbToken) != "" || normalizeTMDBToken(os.Getenv("TMDB_READ_ACCESS_TOKEN")) != ""
}

func (a *App) SetTMDBToken(token string) error {
	token = normalizeTMDBToken(token)
	if token == "" {
		return errors.New("paste a TMDB read access token to continue")
	}
	a.tmdbToken = token
	return nil
}

func normalizeTMDBToken(token string) string {
	token = strings.TrimSpace(token)
	if len(token) >= len("Bearer ") && strings.EqualFold(token[:len("Bearer ")], "Bearer ") {
		token = strings.TrimSpace(token[len("Bearer "):])
	}
	return token
}

func lookupTMDB(ctx context.Context, client *http.Client, baseURL, token string, movie Movie) (movieMetadata, bool, error) {
	token = normalizeTMDBToken(token)
	targetTitle := normalizeMovieTitle(movie.Title)
	for _, searchType := range []string{"movie", "tv"} {
		endpoint, err := url.Parse(strings.TrimRight(baseURL, "/") + "/search/" + searchType)
		if err != nil {
			return movieMetadata{}, false, fmt.Errorf("build TMDB search URL: %w", err)
		}
		query := endpoint.Query()
		query.Set("query", movie.Title)
		endpoint.RawQuery = query.Encode()

		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return movieMetadata{}, false, fmt.Errorf("create TMDB request: %w", err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Accept", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return movieMetadata{}, false, fmt.Errorf("request TMDB %s metadata: %w", searchType, err)
		}

		if response.StatusCode != http.StatusOK {
			return movieMetadata{}, false, tmdbHTTPError(response)
		}
		var results tmdbSearchResponse
		decodeErr := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&results)
		closeErr := response.Body.Close()
		if decodeErr != nil {
			return movieMetadata{}, false, fmt.Errorf("decode TMDB response: %w", decodeErr)
		}
		if closeErr != nil {
			return movieMetadata{}, false, fmt.Errorf("close TMDB response: %w", closeErr)
		}

		var best *tmdbSearchMovie
		bestYearDistance := int(^uint(0) >> 1)
		for _, result := range results.Results {
			title := result.Title
			originalTitle := result.OriginalName
			releaseDate := result.ReleaseDate
			if searchType == "tv" {
				title = result.Name
				originalTitle = result.OriginalTVName
				releaseDate = result.FirstAirDate
			}
			if targetTitle == "" ||
				(targetTitle != normalizeMovieTitle(title) && targetTitle != normalizeMovieTitle(originalTitle)) {
				continue
			}
			year := ""
			if len(releaseDate) >= 4 {
				year = releaseDate[:4]
			}
			distance := 0
			if movie.Year != "" && year != "" {
				distance = yearDifference(movie.Year, year)
			} else if movie.Year != "" {
				distance = bestYearDistance
			}
			if best != nil && distance >= bestYearDistance {
				continue
			}
			candidate := result
			candidate.Title = title
			candidate.ReleaseDate = releaseDate
			best = &candidate
			bestYearDistance = distance
		}
		if best != nil {
			year := ""
			if len(best.ReleaseDate) >= 4 {
				year = best.ReleaseDate[:4]
			}
			metadata := movieMetadata{
				Title:       best.Title,
				Year:        year,
				Overview:    best.Overview,
				PosterURL:   tmdbImage(best.PosterPath, "w500"),
				BackdropURL: tmdbImage(best.BackdropPath, "w1280"),
			}
			genres, cast, crew, err := lookupTMDBPeople(ctx, client, baseURL, token, best.ID, searchType)
			if err != nil {
				return metadata, true, fmt.Errorf("fetch TMDB details for %q: %w", movie.Title, err)
			}
			metadata.Genres = genres
			metadata.Cast = cast
			metadata.Crew = crew
			return metadata, true, nil
		}
	}
	return movieMetadata{}, false, nil
}

func yearDifference(first, second string) int {
	firstYear := 0
	secondYear := 0
	if _, err := fmt.Sscanf(first, "%d", &firstYear); err != nil {
		return int(^uint(0) >> 1)
	}
	if _, err := fmt.Sscanf(second, "%d", &secondYear); err != nil {
		return int(^uint(0) >> 1)
	}
	difference := firstYear - secondYear
	if difference < 0 {
		difference = -difference
	}
	return difference
}

func normalizeMovieTitle(title string) string {
	var normalized strings.Builder
	for _, char := range strings.ToLower(title) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			normalized.WriteRune(char)
		}
	}
	return normalized.String()
}

func tmdbImage(path, size string) string {
	if path == "" || !strings.HasPrefix(path, "/") {
		return ""
	}
	return tmdbImageURL + "/" + size + path
}

func tmdbRequestJSON(ctx context.Context, client *http.Client, endpoint, token string, target interface{}) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return tmdbHTTPError(response)
	}
	defer response.Body.Close()
	return json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(target)
}

func tmdbHTTPError(response *http.Response) error {
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<10))
	closeErr := response.Body.Close()
	message := strings.TrimSpace(string(body))
	err := fmt.Errorf("TMDB returned HTTP %d", response.StatusCode)
	if message != "" {
		err = fmt.Errorf("%w: %s", err, message)
	}
	if readErr != nil {
		return fmt.Errorf("%w (read error response: %v)", err, readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("%w (close error response: %v)", err, closeErr)
	}
	return err
}

func lookupTMDBPeople(ctx context.Context, client *http.Client, baseURL, token string, id int64, searchType string) ([]string, []string, []string, error) {
	if id == 0 {
		return nil, nil, nil, nil
	}
	detailsURL := strings.TrimRight(baseURL, "/") + "/" + searchType + "/" + fmt.Sprintf("%d", id)
	var details struct {
		Genres []tmdbNamed `json:"genres"`
	}
	if err := tmdbRequestJSON(ctx, client, detailsURL, token, &details); err != nil {
		return nil, nil, nil, err
	}
	creditsPath := "/credits"
	if searchType == "tv" {
		creditsPath = "/aggregate_credits"
	}
	var credits tmdbDetails
	if err := tmdbRequestJSON(ctx, client, detailsURL+creditsPath, token, &credits); err != nil {
		return nil, nil, nil, err
	}
	genres := make([]string, 0, len(details.Genres))
	for _, genre := range details.Genres {
		genres = append(genres, genre.Name)
	}
	cast := make([]string, 0, len(credits.Cast))
	for index, person := range credits.Cast {
		if index == 12 {
			break
		}
		cast = append(cast, person.Name)
	}
	crewSet := make(map[string]bool)
	crew := make([]string, 0)
	for _, person := range credits.Crew {
		jobs := person.Jobs
		if len(jobs) == 0 {
			jobs = []tmdbNamed{{Job: person.Job}}
		}
		for _, job := range jobs {
			jobName := job.Job
			if jobName == "Director" || jobName == "Producer" || jobName == "Writer" ||
				jobName == "Screenplay" || jobName == "Creator" || jobName == "Executive Producer" {
				if !crewSet[person.Name] {
					crewSet[person.Name] = true
					crew = append(crew, person.Name)
				}
			}
		}
	}
	return genres, cast, crew, nil
}

func (a *App) RefreshMetadata() (MetadataRefreshResult, error) {
	token := normalizeTMDBToken(a.tmdbToken)
	if token == "" {
		token = normalizeTMDBToken(os.Getenv("TMDB_READ_ACCESS_TOKEN"))
	}
	if token == "" {
		return MetadataRefreshResult{}, errors.New("set TMDB_READ_ACCESS_TOKEN and restart Local Cinema to fetch online metadata")
	}

	result := MetadataRefreshResult{}
	client := &http.Client{Timeout: 15 * time.Second}
	for index, movie := range a.movies {
		if cached, exists := a.metadata[movie.ID]; exists &&
			len(cached.Genres) > 0 && len(cached.Cast) > 0 && len(cached.Crew) > 0 {
			continue
		}
		metadata, found, err := lookupTMDB(context.Background(), client, a.tmdbAPIURL, token, movie)
		if err != nil {
			if found {
				a.metadata[movie.ID] = metadata
			}
			if saveErr := a.saveMetadata(); saveErr != nil {
				return result, fmt.Errorf("lookup %q: %w (also couldn't save cache: %v)", movie.Title, err, saveErr)
			}
			return result, fmt.Errorf("lookup %q: %w", movie.Title, err)
		}
		if found {
			a.metadata[movie.ID] = metadata
			result.Updated++
		} else {
			result.Unmatched++
		}
		if index < len(a.movies)-1 {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if err := a.saveMetadata(); err != nil {
		return result, fmt.Errorf("save movie metadata: %w", err)
	}
	result.Movies = a.ListMovies()
	return result, nil
}

func (a *App) loadMetadata() error {
	path, err := a.metadataPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			a.metadata = make(map[string]movieMetadata)
			return nil
		}
		return err
	}
	var metadata map[string]movieMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return err
	}
	if metadata == nil {
		metadata = make(map[string]movieMetadata)
	}
	a.metadata = metadata
	return nil
}

func (a *App) saveMetadata() error {
	path, err := a.metadataPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(a.metadata)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func (a *App) metadataPath() (string, error) {
	settings, err := a.settingsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(settings), "metadata.json"), nil
}
