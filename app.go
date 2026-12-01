package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var (
	yearPattern     = regexp.MustCompile(`(19|20)\d{2}`)
	folderYear      = regexp.MustCompile(`\(((?:19|20)\d{2})\)`)
	yearSuffix      = regexp.MustCompile(`(?i)[\s._-](?:19|20)\d{2}(?:[\s._-].*)?$`)
	sitePrefix      = regexp.MustCompile(`(?i)^www[.\s-]*[\w.-]+\s+-\s+`)
	bracketPattern  = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`)
	releaseSuffix   = regexp.MustCompile(`(?i)(?:[\s._-]+(?:tamil|malayalam|kannada|hindi|telugu|hq))+$`)
	seasonSuffix    = regexp.MustCompile(`(?i)(?:[\s._-]+(?:season[\s._-]*\d+|s\d{1,2}(?:e\d{1,2})?))+$`)
	qualityPattern  = regexp.MustCompile(`(?i)\b(2160p|1080p|720p|480p|4k|bluray|brrip|bdrip|webrip|web-dl|hdrip|hdtv|x264|x265|h\.?264|h\.?265|hevc|yify|yts|aac|ddp?5?\.?1|dts|proper|repack|remastered|extended|limited|internal)\b.*$`)
	videoExtensions = map[string]bool{
		".avi": true, ".m4v": true, ".mkv": true, ".mov": true,
		".mp4": true, ".mpeg": true, ".mpg": true, ".ogv": true,
		".webm": true, ".wmv": true,
	}
	imageExtensions = map[string]bool{
		".jpeg": true, ".jpg": true, ".png": true, ".webp": true,
	}
)

type Movie struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Year        string   `json:"year"`
	Quality     string   `json:"quality"`
	FileName    string   `json:"fileName"`
	Size        string   `json:"size"`
	AddedAt     int64    `json:"addedAt"`
	PosterURL   string   `json:"posterUrl"`
	BackdropURL string   `json:"backdropUrl"`
	Overview    string   `json:"overview"`
	Genres      []string `json:"genres"`
	Cast        []string `json:"cast"`
	Crew        []string `json:"crew"`
	mediaPath   string
	poster      string
}

type TrashEntry struct {
	ID           string `json:"id"`
	OriginalPath string `json:"originalPath"`
	TrashPath    string `json:"trashPath"`
	DeletedAt    int64  `json:"deletedAt"`
	Movie        Movie  `json:"movie"`
}

type librarySettings struct {
	Folder string `json:"folder"`
}

type App struct {
	ctx            context.Context
	folder         string
	movies         []Movie
	mediaURL       string
	server         *http.Server
	mediaServerErr string
	scanErr        string
	settingsErr    string
	metadataErr    string
	metadata       map[string]movieMetadata
	trash          []TrashEntry
	tmdbAPIURL     string
	tmdbToken      string
}

func NewApp() *App {
	return &App{
		metadata:   make(map[string]movieMetadata),
		tmdbAPIURL: tmdbAPIURL,
		tmdbToken:  strings.TrimSpace(os.Getenv("TMDB_READ_ACCESS_TOKEN")),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.folder = a.defaultFolder()
	if err := a.loadTrash(); err != nil {
		log.Printf("read trash: %v", err)
		a.settingsErr = fmt.Sprintf("Could not read trash: %v", err)
	}
	saved, settingsErr := a.readSettings()
	if settingsErr != nil && !errors.Is(settingsErr, os.ErrNotExist) {
		log.Printf("read library settings: %v", settingsErr)
		a.settingsErr = fmt.Sprintf("Could not read library settings: %v", settingsErr)
	}
	if settingsErr == nil && saved.Folder != "" {
		if info, statErr := os.Stat(saved.Folder); statErr == nil && info.IsDir() {
			a.folder = saved.Folder
		}
	}
	if err := a.loadMetadata(); err != nil {
		log.Printf("read online movie metadata: %v", err)
		a.metadataErr = fmt.Sprintf("Could not read online movie metadata: %v", err)
	}
	if err := a.startMediaServer(); err != nil {
		log.Printf("start media server: %v", err)
		a.mediaServerErr = fmt.Sprintf("Local video server couldn't start: %v", err)
	}
	if err := a.scanFolder(a.folder); err != nil {
		log.Printf("scan movie library: %v", err)
	}
}

func (a *App) shutdown(ctx context.Context) {
	if a.server != nil {
		if err := a.server.Close(); err != nil {
			log.Printf("stop media server: %v", err)
		}
	}
}

func (a *App) defaultFolder() string {
	if folder := os.Getenv("CINEMA_LIBRARY"); folder != "" {
		return folder
	}
	workingDir, err := os.Getwd()
	if err == nil && isAppFolder(workingDir) {
		return filepath.Dir(workingDir)
	}
	executable, err := os.Executable()
	if err == nil {
		executableDir := filepath.Dir(executable)
		for folder := executableDir; ; folder = filepath.Dir(folder) {
			if isAppFolder(folder) {
				return filepath.Dir(folder)
			}
			if filepath.Dir(folder) == folder {
				break
			}
		}
		return executableDir
	}
	if workingDir != "" {
		return workingDir
	}
	return "."
}

func isAppFolder(folder string) bool {
	_, goModErr := os.Stat(filepath.Join(folder, "go.mod"))
	_, frontendErr := os.Stat(filepath.Join(folder, "frontend"))
	return goModErr == nil && frontendErr == nil
}

func (a *App) startMediaServer() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	a.mediaURL = "http://" + listener.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/media/", a.serveMedia)
	mux.HandleFunc("/poster/", a.servePoster)
	a.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := a.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("media server: %v", err)
		}
	}()
	return nil
}

func (a *App) ListMovies() []Movie {
	result := make([]Movie, len(a.movies))
	copy(result, a.movies)
	for i := range result {
		result[i].mediaPath = ""
		result[i].poster = ""
		if metadata, ok := a.metadata[result[i].ID]; ok {
			if metadata.Title != "" {
				result[i].Title = metadata.Title
			}
			if metadata.Year != "" {
				result[i].Year = metadata.Year
			}
			result[i].PosterURL = metadata.PosterURL
			result[i].BackdropURL = metadata.BackdropURL
			result[i].Overview = metadata.Overview
			result[i].Genres = metadata.Genres
			result[i].Cast = metadata.Cast
			result[i].Crew = metadata.Crew
		}
		if result[i].PosterURL == "" && a.movies[i].poster != "" {
			result[i].PosterURL = a.mediaURL + "/poster/" + result[i].ID
		}
	}
	return result
}

func (a *App) GetFolder() string {
	return a.folder
}

func (a *App) StartupError() string {
	var messages []string
	if a.mediaServerErr != "" {
		messages = append(messages, a.mediaServerErr)
	}
	if a.scanErr != "" {
		messages = append(messages, a.scanErr)
	}
	if a.settingsErr != "" {
		messages = append(messages, a.settingsErr)
	}
	if a.metadataErr != "" {
		messages = append(messages, a.metadataErr)
	}
	return strings.Join(messages, "; ")
}

func (a *App) ChooseFolder() ([]Movie, error) {
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Choose your movie library",
		DefaultDirectory: a.folder,
	})
	if err != nil {
		return nil, err
	}
	if folder == "" {
		return a.ListMovies(), nil
	}
	if err := a.scanFolder(folder); err != nil {
		return nil, err
	}
	if err := a.writeSettings(); err != nil {
		log.Printf("save library folder: %v", err)
		a.settingsErr = fmt.Sprintf("Could not save library settings: %v", err)
	} else {
		a.settingsErr = ""
	}
	return a.ListMovies(), nil
}

func (a *App) RefreshLibrary() ([]Movie, error) {
	if err := a.scanFolder(a.folder); err != nil {
		return nil, err
	}
	return a.ListMovies(), nil
}

func (a *App) trashPath() (string, error) {
	settings, err := a.settingsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(settings), "trash"), nil
}

func (a *App) trashManifestPath() (string, error) {
	settings, err := a.settingsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(settings), "trash.json"), nil
}

func (a *App) loadTrash() error {
	path, err := a.trashManifestPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			a.trash = []TrashEntry{}
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &a.trash)
}

func (a *App) saveTrash() error {
	path, err := a.trashManifestPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(a.trash)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func copyFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (a *App) MoveToTrash(id string) ([]Movie, error) {
	movie := a.findMovie(id)
	if movie == nil {
		return nil, fmt.Errorf("movie %q is no longer in the library", id)
	}
	trashDir, err := a.trashPath()
	if err != nil {
		return nil, err
	}
	trashFile := filepath.Join(trashDir, id+"-"+filepath.Base(movie.mediaPath))
	if err := copyFile(movie.mediaPath, trashFile); err != nil {
		return nil, fmt.Errorf("copy movie to trash: %w", err)
	}
	if err := os.Remove(movie.mediaPath); err != nil {
		os.Remove(trashFile)
		return nil, fmt.Errorf("remove movie from library: %w", err)
	}
	publicMovie := *movie
	publicMovie.mediaPath = ""
	publicMovie.poster = ""
	a.trash = append(a.trash, TrashEntry{
		ID: id, OriginalPath: movie.mediaPath, TrashPath: trashFile,
		DeletedAt: time.Now().Unix(), Movie: publicMovie,
	})
	if err := a.saveTrash(); err != nil {
		return nil, fmt.Errorf("save trash: %w", err)
	}
	if err := a.scanFolder(a.folder); err != nil {
		log.Printf("rescan after trash: %v", err)
	}
	return a.ListMovies(), nil
}

func (a *App) ListTrash() []TrashEntry {
	result := make([]TrashEntry, len(a.trash))
	copy(result, a.trash)
	return result
}

func (a *App) RestoreFromTrash(id string) ([]TrashEntry, error) {
	for i, entry := range a.trash {
		if entry.ID != id {
			continue
		}
		if err := copyFile(entry.TrashPath, entry.OriginalPath); err != nil {
			return nil, fmt.Errorf("restore movie: %w", err)
		}
		if err := os.Remove(entry.TrashPath); err != nil {
			return nil, fmt.Errorf("remove restored trash copy: %w", err)
		}
		a.trash = append(a.trash[:i], a.trash[i+1:]...)
		if err := a.saveTrash(); err != nil {
			return nil, fmt.Errorf("save trash: %w", err)
		}
		if err := a.scanFolder(a.folder); err != nil {
			return nil, fmt.Errorf("rescan restored library: %w", err)
		}
		return a.ListTrash(), nil
	}
	return nil, fmt.Errorf("trash item %q was not found", id)
}

func (a *App) DeletePermanently(id string) ([]TrashEntry, error) {
	for i, entry := range a.trash {
		if entry.ID != id {
			continue
		}
		if err := os.Remove(entry.TrashPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("permanently delete movie: %w", err)
		}
		a.trash = append(a.trash[:i], a.trash[i+1:]...)
		if err := a.saveTrash(); err != nil {
			return nil, fmt.Errorf("save trash: %w", err)
		}
		return a.ListTrash(), nil
	}
	return nil, fmt.Errorf("trash item %q was not found", id)
}

func (a *App) scanFolder(folder string) (scanErr error) {
	defer func() {
		if scanErr != nil {
			a.scanErr = scanErr.Error()
		} else {
			a.scanErr = ""
		}
	}()
	absFolder, err := filepath.Abs(folder)
	if err != nil {
		return fmt.Errorf("resolve library folder: %w", err)
	}
	info, err := os.Stat(absFolder)
	if err != nil {
		return fmt.Errorf("open library folder: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("library path is not a folder")
	}

	type candidate struct {
		path string
	}
	groups := make(map[string]candidate)
	posters := make(map[string]string)
	trashed := make(map[string]bool)
	for _, entry := range a.trash {
		trashed[filepath.Clean(entry.OriginalPath)] = true
	}
	var walkFailures []string
	walkErr := filepath.WalkDir(absFolder, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == absFolder {
				return walkErr
			}
			base := filepath.Base(path)
			if (entry == nil || entry.IsDir()) && (base == "lost+found" || base == "node_modules" || strings.HasPrefix(base, ".")) {
				return nil
			}
			walkFailures = append(walkFailures, fmt.Sprintf("%s: %v", path, walkErr))
			return nil
		}
		if entry.IsDir() {
			if path != absFolder && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "lost+found" || entry.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if imageExtensions[ext] {
			if !isArtworkImage(entry.Name()) {
				return nil
			}
			dir := filepath.Dir(path)
			if posters[dir] == "" {
				posters[dir] = path
			}
			return nil
		}
		if !videoExtensions[ext] {
			return nil
		}
		if trashed[filepath.Clean(path)] {
			return nil
		}
		group := filepath.Dir(path)
		if group == absFolder {
			group = path
		}
		current := groups[group]
		if current.path == "" {
			current.path = path
		}
		groups[group] = current
		return nil
	})
	if walkErr != nil {
		return fmt.Errorf("scan library: %w", walkErr)
	}

	movies := make([]Movie, 0, len(groups))
	for _, item := range groups {
		if item.path == "" {
			continue
		}
		stat, err := os.Stat(item.path)
		if err != nil {
			walkFailures = append(walkFailures, fmt.Sprintf("%s: %v", item.path, err))
			continue
		}
		movie := makeMovie(item.path, posters[filepath.Dir(item.path)], stat, absFolder)
		movies = append(movies, movie)
	}
	sort.Slice(movies, func(i, j int) bool {
		return strings.ToLower(movies[i].Title) < strings.ToLower(movies[j].Title)
	})
	a.folder = absFolder
	a.movies = movies
	if len(walkFailures) > 0 {
		return fmt.Errorf("could not read %d library item(s): %s", len(walkFailures), strings.Join(walkFailures, "; "))
	}
	return nil
}

func isArtworkImage(name string) bool {
	name = strings.ToLower(name)
	return !strings.HasPrefix(name, "www.") &&
		!strings.Contains(name, "yts") &&
		!strings.Contains(name, "yify") &&
		!strings.Contains(name, "movierulz")
}

func makeMovie(path, poster string, info os.FileInfo, root string) Movie {
	sum := sha256.Sum256([]byte(path))
	title, year := movieName(path, root)
	return Movie{
		ID:        hex.EncodeToString(sum[:8]),
		Title:     title,
		Year:      year,
		Quality:   movieQuality(path),
		FileName:  filepath.Base(path),
		Size:      formatSize(info.Size()),
		AddedAt:   info.ModTime().Unix(),
		PosterURL: "",
		mediaPath: path,
		poster:    poster,
	}
}

func movieName(path, root string) (string, string) {
	name := filepath.Base(filepath.Dir(path))
	if filepath.Dir(path) == root {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	name = sitePrefix.ReplaceAllString(name, "")
	year := ""
	if match := folderYear.FindStringSubmatch(name); len(match) > 1 {
		year = match[1]
	} else if match := yearPattern.FindString(name); match != "" {
		year = match
	}
	name = bracketPattern.ReplaceAllString(name, " ")
	name = qualityPattern.ReplaceAllString(name, "")
	name = yearSuffix.ReplaceAllString(name, "")
	name = releaseSuffix.ReplaceAllString(strings.TrimSpace(name), "")
	name = seasonSuffix.ReplaceAllString(strings.TrimSpace(name), "")
	name = strings.ReplaceAll(name, ".", " ")
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.Join(strings.Fields(name), " ")
	return strings.TrimSpace(name), year
}

func movieQuality(path string) string {
	name := strings.ToLower(path)
	for _, quality := range []string{"2160p", "4k", "1080p", "720p", "480p"} {
		if strings.Contains(name, quality) {
			return strings.ToUpper(quality)
		}
	}
	return strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))
}

func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return strconv.FormatInt(size, 10) + " B"
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	for _, label := range units {
		value /= unit
		if value < unit || label == "TB" {
			return fmt.Sprintf("%.1f %s", value, label)
		}
	}
	return ""
}

func (a *App) serveMedia(w http.ResponseWriter, r *http.Request) {
	movie := a.findMovie(strings.TrimPrefix(r.URL.Path, "/media/"))
	if movie == nil {
		http.NotFound(w, r)
		return
	}
	contentType := mime.TypeByExtension(filepath.Ext(movie.mediaPath))
	if contentType == "" {
		switch strings.ToLower(filepath.Ext(movie.mediaPath)) {
		case ".mkv":
			contentType = "video/x-matroska"
		case ".avi":
			contentType = "video/x-msvideo"
		case ".m4v":
			contentType = "video/mp4"
		case ".ogv":
			contentType = "video/ogg"
		case ".wmv":
			contentType = "video/x-ms-wmv"
		}
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	http.ServeFile(w, r, movie.mediaPath)
}

func (a *App) servePoster(w http.ResponseWriter, r *http.Request) {
	movie := a.findMovie(strings.TrimPrefix(r.URL.Path, "/poster/"))
	if movie == nil || movie.poster == "" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, movie.poster)
}

func (a *App) findMovie(id string) *Movie {
	for i := range a.movies {
		if a.movies[i].ID == id {
			return &a.movies[i]
		}
	}
	return nil
}

func (a *App) MediaURL(id string) string {
	if a.findMovie(id) == nil {
		return ""
	}
	return a.mediaURL + "/media/" + id
}

func (a *App) PlayInMPV(id string) (bool, error) {
	movie := a.findMovie(id)
	if movie == nil {
		return false, fmt.Errorf("movie %q is no longer in the library", id)
	}
	mpv, err := exec.LookPath("mpv")
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("find MPV player: %w", err)
	}
	command := exec.Command(mpv, "--save-position-on-quit", "--", movie.mediaPath)
	if err := command.Start(); err != nil {
		return false, fmt.Errorf("start MPV player: %w", err)
	}
	if err := command.Process.Release(); err != nil {
		return false, fmt.Errorf("release MPV process: %w", err)
	}
	return true, nil
}

func (a *App) readSettings() (librarySettings, error) {
	path, err := a.settingsPath()
	if err != nil {
		return librarySettings{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return librarySettings{}, err
	}
	var settings librarySettings
	err = json.Unmarshal(data, &settings)
	return settings, err
}

func (a *App) writeSettings() error {
	path, err := a.settingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(librarySettings{Folder: a.folder})
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func (a *App) settingsPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "local-cinema", "settings.json"), nil
}
