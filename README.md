# Local Cinema

A Wails desktop library for browsing and playing movies stored on your computer. The app scans this folder by default; use **Library folder** to choose another folder. Movie folders can include a local `.jpg`, `.jpeg`, `.png`, or `.webp` image for artwork.

## Run

Requirements: Go 1.26+, Node.js/npm, Wails v2, GTK 3, and WebKit2GTK 4.1 development packages.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
wails dev
```

Build a desktop application with `wails build`. To use a different default movie folder, set `CINEMA_LIBRARY=/path/to/movies`.

When MPV is installed, **Play film** opens the selected file in MPV and MPV saves its playback position for the next time you open it. Otherwise, playback falls back to the built-in player, which remembers your position locally. Playback support depends on the system WebKit media codecs. Online lookups are opt-in and do not move or upload your movie files.

## Online movie details

For non-commercial personal use, get a TMDB API Read Access Token. Click **Online details** and enter it when prompted, or set `TMDB_READ_ACCESS_TOKEN` before starting the app. Only movie titles and years are sent to TMDB's API; no file paths or video data are sent. Results are cached in your user config directory. The token stays in memory and is not saved to disk.

TMDB requires attribution. This product uses the TMDB API but is not endorsed or certified by TMDB.
