const app = window.go?.main?.App;
function readStorage(key, fallback) {
  try {
    const value = JSON.parse(localStorage.getItem(key) || "null");
    return value ?? fallback;
  } catch {
    return fallback;
  }
}
const state = {
  movies: [],
  featured: null,
  activeMovie: null,
  activeView: "discover",
  trash: [],
  filter: "all",
  listLayout: false,
  saved: new Set(readStorage("local-cinema-saved", [])),
  watched: readStorage("local-cinema-watched", {}),
  query: "",
  toastTimer: null,
};

const $ = (selector) => document.querySelector(selector);
const grid = $("#movie-grid");
const palette = ["#738256", "#566c77", "#776257", "#58647d", "#866c46", "#5a7765", "#79585c"];

function safeCall(name, ...args) {
  const method = app?.[name];
  if (!method) return Promise.reject(new Error("Local Cinema must be running as a desktop app."));
  return method(...args);
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[char]);
}

function showToast(message) {
  const toast = $("#toast");
  toast.textContent = message;
  toast.classList.add("visible");
  clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => toast.classList.remove("visible"), 2500);
}

function setStatus(message, isError = false) {
  $("#status-text").textContent = message;
  $("#status-text").classList.toggle("error-text", isError);
  $(".status-dot").style.background = isError ? "#ff947c" : "";
}

function selectRandomFeatured(movies) {
  if (!Array.isArray(movies) || movies.length === 0) return null;
  const previousID = readStorage("local-cinema-featured", null);
  const candidates = movies.length > 1
    ? movies.filter((movie) => movie.id !== previousID)
    : movies;
  const featured = candidates[Math.floor(Math.random() * candidates.length)];
  localStorage.setItem("local-cinema-featured", JSON.stringify(featured.id));
  return featured;
}

function posterMarkup(movie, index, large = false) {
  const accent = palette[index % palette.length];
  const fallback = `<div class="poster-placeholder" style="--poster-accent:${accent}"><span>${escapeHTML(movie.title)}</span></div>`;
  if (movie.posterUrl) {
    return `${fallback}<img class="poster-img" src="${escapeHTML(movie.posterUrl)}" alt="" loading="${large ? "eager" : "lazy"}" onerror="this.remove()">`;
  }
  return fallback;
}

function visibleMovies() {
  let movies = state.movies;
  if (state.activeView === "my-list") movies = movies.filter((movie) => state.saved.has(movie.id));
  if (state.query) {
    const query = state.query.toLowerCase();
    movies = movies.filter((movie) =>
      [movie.title, movie.year, movie.fileName, ...(movie.genres || []), ...(movie.cast || []), ...(movie.crew || [])]
        .join(" ").toLowerCase().includes(query)
    );
  }
  if (state.filter.startsWith("genre:")) {
    const genre = state.filter.slice(6).toLowerCase();
    movies = movies.filter((movie) => (movie.genres || []).some((item) => item.toLowerCase() === genre));
  }
  if (state.filter === "recent") movies = [...movies].sort((a, b) => b.addedAt - a.addedAt);
  if (state.filter === "4k") movies = movies.filter((movie) => ["4K", "2160P"].includes(movie.quality));
  return movies;
}

function render() {
  const movies = visibleMovies();
  grid.innerHTML = "";
  if (state.activeView === "trash") {
    renderTrash();
    return;
  }
  grid.classList.toggle("list-layout", state.listLayout);
  $("#movie-count").textContent = state.activeView === "my-list" || state.query || state.filter !== "all"
    ? String(movies.length)
    : String(state.movies.length);
  $("#list-count").textContent = state.saved.size ? String(state.saved.size) : "";
  $("#section-title").textContent = state.activeView === "my-list"
    ? "My list"
    : state.query ? "Search results" : "The collection";
  $("#section-overline").textContent = state.activeView === "my-list" ? "SAVED FOR LATER" : state.query ? "YOUR SEARCH" : "CURATED FOR YOUR SHELF";

  movies.forEach((movie, index) => {
    const card = document.createElement("article");
    card.className = "movie-card";
    card.style.animationDelay = `${Math.min(index * 24, 220)}ms`;
    const poster = posterMarkup(movie, index);
    card.innerHTML = `
      <div class="poster-wrap">
        ${poster}
        <span class="poster-quality">${escapeHTML(movie.quality || "FILM")}</span>
        <div class="poster-actions">
          <button class="poster-action play-card" title="Play film" aria-label="Play ${escapeHTML(movie.title)}">${playIcon()}</button>
          <button class="poster-action save-card ${state.saved.has(movie.id) ? "saved" : ""}" title="${state.saved.has(movie.id) ? "Remove from" : "Add to"} My list" aria-label="Save ${escapeHTML(movie.title)}">${bookmarkIcon(state.saved.has(movie.id))}</button>
          <button class="poster-action delete-card" title="Move to Trash" aria-label="Move ${escapeHTML(movie.title)} to Trash">
            <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M4 7h16M9 7V4h6v3m3 0-1 13H7L6 7m4 4v5m4-5v5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>
          </button>
        </div>
      </div>
      <div class="card-info">
        <div class="card-title" title="${escapeHTML(movie.title)}">${escapeHTML(movie.title)}</div>
        ${movie.year ? `<span class="card-year">${escapeHTML(movie.year)}</span>` : ""}
        <div class="card-subtitle">${escapeHTML(movie.size)}${movie.fileName ? ` · ${escapeHTML(extension(movie.fileName))}` : ""}</div>
      </div>`;
    card.addEventListener("click", (event) => {
      if (event.target.closest(".delete-card")) {
        event.stopPropagation();
        moveToTrash(movie);
      } else if (event.target.closest(".save-card")) {
        event.stopPropagation();
        toggleSaved(movie);
      } else if (event.target.closest(".play-card")) {
        event.stopPropagation();
        playMovie(movie);
      } else {
        showDetails(movie);
      }
    });
    grid.append(card);
  });

  const empty = movies.length === 0;
  grid.classList.toggle("hidden", empty);
  $("#empty-state").classList.toggle("hidden", !empty);
  if (state.activeView === "my-list") {
    $("#empty-title").textContent = "Nothing saved just yet.";
    $("#empty-copy").textContent = "Tap the bookmark on any film to keep it close for your next movie night.";
    $("#empty-choose").classList.add("hidden");
  } else if (state.query || state.filter !== "all") {
    $("#empty-title").textContent = "No films found.";
    $("#empty-copy").textContent = "Try another search or choose a different filter.";
    $("#empty-choose").classList.add("hidden");
  } else {
    $("#empty-title").textContent = state.movies.length ? "Your shelf is waiting." : "Your shelf is waiting.";
    $("#empty-copy").textContent = "Choose the folder where you keep your movies to bring your collection to life.";
    $("#empty-choose").classList.remove("hidden");
  }
}

function renderTrash() {
  grid.classList.remove("list-layout");
  grid.classList.remove("hidden");
  $("#empty-state").classList.add("hidden");
  $("#section-title").textContent = "Trash";
  $("#section-overline").textContent = "RECOVERABLE ITEMS";
  $("#movie-count").textContent = String(state.trash.length);
  grid.innerHTML = "";
  state.trash.forEach((entry) => {
    const card = document.createElement("article");
    card.className = "movie-card trash-card";
    card.innerHTML = `
      <div class="trash-row">
        <div>
          <div class="card-title">${escapeHTML(entry.movie.title)}</div>
          <div class="card-subtitle">${escapeHTML(entry.movie.fileName)} · deleted ${new Date(entry.deletedAt * 1000).toLocaleDateString()}</div>
        </div>
        <div class="trash-actions">
          <button class="button button-quiet restore-trash">Restore</button>
          <button class="button delete-forever">Delete forever</button>
        </div>
      </div>`;
    card.querySelector(".restore-trash").addEventListener("click", () => restoreTrash(entry.id));
    card.querySelector(".delete-forever").addEventListener("click", () => permanentDelete(entry.id));
    grid.append(card);
  });
  if (state.trash.length === 0) {
    grid.classList.add("hidden");
    $("#empty-state").classList.remove("hidden");
    $("#empty-title").textContent = "Trash is empty.";
    $("#empty-copy").textContent = "Deleted films can be restored or permanently removed here.";
    $("#empty-choose").classList.add("hidden");
  }
}

function renderHero() {
  const movie = state.featured;
  if (!movie) {
    $("#hero-art").style.backgroundImage = "";
    $("#hero-art").classList.remove("has-art");
    $("#hero-kicker").textContent = "A LITTLE SOMETHING FOR TONIGHT";
    $("#hero-title").innerHTML = "Your next<br>great watch.";
    $("#hero-copy").textContent = "A home for all the films you’ve collected. Pick a title, get comfortable, and press play.";
    $("#hero-meta").innerHTML = "";
    $("#hero-index-current").textContent = "00";
    $("#hero-index-total").textContent = "00";
    $("#hero-play").disabled = true;
    $("#hero-details").disabled = true;
    return;
  }
  const index = state.movies.indexOf(movie);
  $("#hero-kicker").textContent = "A LITTLE SOMETHING FOR TONIGHT";
  $("#hero-title").textContent = movie.title;
  $("#hero-copy").textContent = "From your personal collection. Ready to watch, right here at home.";
  $("#hero-meta").innerHTML = `${movie.year ? `<span>${escapeHTML(movie.year)}</span><i class="meta-dot"></i>` : ""}<span>${escapeHTML(movie.size)}</span><i class="meta-dot"></i><span class="quality-pill">${escapeHTML(movie.quality || "FILM")}</span>`;
  $("#hero-index-current").textContent = String(index + 1).padStart(2, "0");
  $("#hero-index-total").textContent = String(state.movies.length).padStart(2, "0");
  $("#hero-play").disabled = false;
  $("#hero-details").disabled = false;
  const art = $("#hero-art");
  const heroArtwork = movie.backdropUrl || movie.posterUrl;
  if (heroArtwork) {
    art.style.backgroundImage = `url("${heroArtwork}")`;
    art.classList.add("has-art");
    art.onerror = () => art.classList.remove("has-art");
  } else {
    art.style.backgroundImage = "";
    art.classList.remove("has-art");
  }
}

function renderGenreFilters() {
  const genres = new Set();
  state.movies.forEach((movie) => (movie.genres || []).forEach((genre) => genres.add(genre)));
  document.querySelectorAll("[data-filter^='genre:']").forEach((button) => button.remove());
  [...genres].sort().slice(0, 10).forEach((genre) => {
    const button = document.createElement("button");
    button.className = "filter-chip";
    button.dataset.filter = `genre:${genre}`;
    button.textContent = genre;
    button.addEventListener("click", () => {
      state.filter = button.dataset.filter;
      document.querySelectorAll(".filter-chip").forEach((item) => item.classList.toggle("selected", item === button));
      render();
    });
    $(".filter-row").append(button);
  });
  document.querySelectorAll(".filter-chip").forEach((item) => {
    item.classList.toggle("selected", item.dataset.filter === state.filter);
  });
}

function extension(fileName) {
  return fileName.split(".").pop()?.toUpperCase() || "VIDEO";
}

function playIcon() {
  return '<svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M8 5.5c0-.8.9-1.3 1.6-.9l9.1 6c.6.4.6 1.3 0 1.7l-9.1 6c-.7.4-1.6-.1-1.6-.9V5.5Z" fill="currentColor"/></svg>';
}

function bookmarkIcon(saved) {
  return `<svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M6.5 5.5A1.5 1.5 0 0 1 8 4h8a1.5 1.5 0 0 1 1.5 1.5V20l-5.5-3.5L6.5 20V5.5Z" ${saved ? 'fill="currentColor" stroke="currentColor"' : 'stroke="currentColor"'} stroke-width="1.5" stroke-linejoin="round"/></svg>`;
}

function toggleSaved(movie) {
  if (state.saved.has(movie.id)) {
    state.saved.delete(movie.id);
    showToast("Removed from My list");
  } else {
    state.saved.add(movie.id);
    showToast("Saved to My list");
  }
  localStorage.setItem("local-cinema-saved", JSON.stringify([...state.saved]));
  render();
  if (state.activeMovie?.id === movie.id) updateSaveButton();
}

async function moveToTrash(movie) {
  if (!confirm(`Move "${movie.title}" to Trash?`)) return;
  try {
    state.movies = await safeCall("MoveToTrash", movie.id);
    state.trash = await safeCall("ListTrash");
    state.featured = selectRandomFeatured(state.movies);
    renderGenreFilters();
    renderHero();
    render();
    showToast("Moved to Trash");
  } catch (error) {
    showToast(error.message || "Could not move the film to Trash.");
  }
}

async function restoreTrash(id) {
  try {
    state.trash = await safeCall("RestoreFromTrash", id);
    state.movies = await safeCall("ListMovies");
    state.featured = selectRandomFeatured(state.movies);
    renderGenreFilters();
    renderHero();
    render();
    showToast("Restored to the library");
  } catch (error) {
    showToast(error.message || "Could not restore the film.");
  }
}

async function permanentDelete(id) {
  if (!confirm("Permanently delete this film? This cannot be undone.")) return;
  try {
    state.trash = await safeCall("DeletePermanently", id);
    render();
    showToast("Deleted permanently");
  } catch (error) {
    showToast(error.message || "Could not delete the film.");
  }
}

function showDetails(movie) {
  state.activeMovie = movie;
  const art = $("#details-art");
  art.innerHTML = posterMarkup(movie, state.movies.indexOf(movie), true);
  art.querySelector(".poster-img")?.classList.add("details-poster");
  $("#modal-title").textContent = movie.title;
  $("#details-meta").innerHTML = `${movie.year ? `${escapeHTML(movie.year)}<i class="meta-dot"></i>` : ""}<span class="quality-pill">${escapeHTML(movie.quality || "FILM")}</span><i class="meta-dot"></i><span>${escapeHTML(movie.size)}</span>`;
  $("#details-description").textContent = movie.overview || "Ready when you are. This film is stored in your local library and plays right here in Local Cinema.";
  const genreText = (movie.genres || []).join(", ");
  const castText = (movie.cast || []).join(", ");
  const crewText = (movie.crew || []).join(", ");
  $("#details-credits").innerHTML =
    (genreText ? `<div><span>Genres</span>${escapeHTML(genreText)}</div>` : "") +
    (castText ? `<div><span>Cast</span>${escapeHTML(castText)}</div>` : "") +
    (crewText ? `<div><span>Crew</span>${escapeHTML(crewText)}</div>` : "");
  $("#details-file").textContent = movie.fileName;
  updateSaveButton();
  $("#details-modal").classList.remove("hidden");
}

function updateSaveButton() {
  const saved = state.saved.has(state.activeMovie?.id);
  $("#save-film").innerHTML = `${bookmarkIcon(saved)} ${saved ? "In My list" : "Add to My list"}`;
}

async function playMovie(movie) {
  state.activeMovie = movie;
  try {
    if (await safeCall("PlayInMPV", movie.id)) {
      $("#details-modal").classList.add("hidden");
      showToast("Playing in MPV");
      return;
    }
  } catch (error) {
    showToast(error.message || "Could not start MPV.");
    return;
  }
  $("#details-modal").classList.add("hidden");
  $("#player-title").textContent = movie.title;
  $("#player-error").classList.add("hidden");
  $("#player-modal").classList.remove("hidden");
  const video = $("#video-player");
  try {
    const url = await safeCall("MediaURL", movie.id);
    if (!url) throw new Error("This film is no longer available. Refresh your library and try again.");
    video.src = url;
    const resumeAt = Number(state.watched[movie.id]) || 0;
    if (resumeAt) {
      video.addEventListener("loadedmetadata", () => { video.currentTime = resumeAt; }, { once: true });
    }
    video.load();
    const playResult = video.play();
    if (playResult?.catch) playResult.catch(() => {});
  } catch (error) {
    $("#player-error").textContent = error.message || "Unable to open this film.";
    $("#player-error").classList.remove("hidden");
  }
}

function closePlayer() {
  const video = $("#video-player");
  savePlaybackPosition(video);
  video.pause();
  video.removeAttribute("src");
  video.load();
  $("#player-modal").classList.add("hidden");
}

function savePlaybackPosition(video) {
  const movie = state.activeMovie;
  if (!movie || !Number.isFinite(video.duration)) return;
  if (video.ended || video.duration - video.currentTime < 30) {
    delete state.watched[movie.id];
  } else if (video.currentTime >= 5) {
    state.watched[movie.id] = Math.floor(video.currentTime);
  }
  localStorage.setItem("local-cinema-watched", JSON.stringify(state.watched));
}

async function loadLibrary(method = "ListMovies") {
  setStatus("Scanning your movie library…");
  try {
    const movies = await safeCall(method);
    state.movies = Array.isArray(movies) ? movies : [];
    state.trash = await safeCall("ListTrash");
    state.featured = selectRandomFeatured(state.movies);
    renderGenreFilters();
    renderHero();
    render();
    const folder = await safeCall("GetFolder");
    $("#folder-path").textContent = folder || "";
    $("#folder-path").title = folder || "";
    const startupError = await safeCall("StartupError");
    setStatus(startupError || `${state.movies.length} ${state.movies.length === 1 ? "film" : "films"} in your library`, Boolean(startupError));
  } catch (error) {
    setStatus(error.message || "Could not scan this library.", true);
  }
}

async function updateOnlineDetails() {
  const button = $("#fetch-metadata");
  try {
    if (!(await safeCall("HasTMDBToken"))) {
      $("#token-error").textContent = "Get a Read Access Token from your TMDB account settings.";
      $("#token-modal").classList.remove("hidden");
      $("#tmdb-token").focus();
      return;
    }
    button.disabled = true;
    button.querySelector("span").textContent = "Searching…";
    setStatus("Searching TMDB for matching posters and details…");
    const result = await safeCall("RefreshMetadata");
    state.movies = result.movies;
    state.featured = selectRandomFeatured(state.movies);
    renderGenreFilters();
    renderHero();
    render();
    setStatus(`${result.updated} updated · ${result.unmatched} not matched`);
  } catch (error) {
    try {
      state.movies = await safeCall("ListMovies");
      state.featured = selectRandomFeatured(state.movies);
      renderHero();
      render();
    } catch (listError) {
      console.error("Could not reload the local movie library:", listError);
    }
    setStatus(error.message || "Could not fetch online details.", true);
  } finally {
    button.disabled = false;
    button.querySelector("span").textContent = "Online details";
  }
}

function closeTokenDialog() {
  $("#tmdb-token").value = "";
  $("#token-error").textContent = "Get a Read Access Token from your TMDB account settings.";
  $("#token-modal").classList.add("hidden");
}

$("#token-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const input = $("#tmdb-token");
  const token = input.value;
  input.value = "";
  $("#token-error").textContent = "";
  try {
    await safeCall("SetTMDBToken", token);
    closeTokenDialog();
    await updateOnlineDetails();
  } catch (error) {
    $("#token-error").textContent = error.message || "Could not use that TMDB token.";
    input.focus();
  }
});

$("#close-token").addEventListener("click", closeTokenDialog);
$("#cancel-token").addEventListener("click", closeTokenDialog);
$("#token-modal").addEventListener("click", (event) => {
  if (event.target === $("#token-modal")) closeTokenDialog();
});

function chooseFolder() {
  setStatus("Opening folder picker…");
  safeCall("ChooseFolder").then(async (movies) => {
    if (!movies) return;
    state.movies = movies;
    state.featured = selectRandomFeatured(state.movies);
    state.trash = await safeCall("ListTrash");
    renderGenreFilters();
    renderHero();
    render();
    const folder = await safeCall("GetFolder");
    $("#folder-path").textContent = folder || "";
    $("#folder-path").title = folder || "";
    const startupError = await safeCall("StartupError");
    setStatus(startupError || `${state.movies.length} ${state.movies.length === 1 ? "film" : "films"} in your library`, Boolean(startupError));
  }).catch((error) => setStatus(error.message || "Could not open that folder.", true));
}

$("#hero-play").addEventListener("click", () => state.featured && playMovie(state.featured));
$("#hero-details").addEventListener("click", () => state.featured && showDetails(state.featured));
$("#details-play").addEventListener("click", () => state.activeMovie && playMovie(state.activeMovie));
$("#save-film").addEventListener("click", () => state.activeMovie && toggleSaved(state.activeMovie));
$("#close-player").addEventListener("click", closePlayer);
$("#choose-folder").addEventListener("click", chooseFolder);
$("#empty-choose").addEventListener("click", chooseFolder);
$("#refresh").addEventListener("click", () => loadLibrary("RefreshLibrary"));
$("#fetch-metadata").addEventListener("click", updateOnlineDetails);

$("#video-player").addEventListener("timeupdate", (event) => savePlaybackPosition(event.currentTarget));
$("#video-player").addEventListener("pause", (event) => savePlaybackPosition(event.currentTarget));
$("#video-player").addEventListener("ended", (event) => savePlaybackPosition(event.currentTarget));
$("#video-player").addEventListener("error", () => {
  if ($("#player-modal").classList.contains("hidden")) return;
  $("#player-error").textContent = "This video format or codec is not supported by your system’s media player.";
  $("#player-error").classList.remove("hidden");
});

document.querySelectorAll(".nav-link").forEach((button) => button.addEventListener("click", () => {
  state.activeView = button.dataset.view;
  document.querySelectorAll(".nav-link").forEach((item) => item.classList.toggle("active", item === button));
  render();
}));
document.querySelectorAll(".filter-chip").forEach((button) => button.addEventListener("click", () => {
  state.filter = button.dataset.filter;
  document.querySelectorAll(".filter-chip").forEach((item) => item.classList.toggle("selected", item === button));
  render();
}));
$("#search").addEventListener("input", (event) => {
  state.query = event.target.value.trim();
  render();
});
$("#grid-view").addEventListener("click", () => {
  state.listLayout = false;
  $("#grid-view").classList.add("active");
  $("#list-view").classList.remove("active");
  render();
});
$("#list-view").addEventListener("click", () => {
  state.listLayout = true;
  $("#list-view").classList.add("active");
  $("#grid-view").classList.remove("active");
  render();
});
document.querySelectorAll("[data-close='details-modal']").forEach((button) => button.addEventListener("click", () => $("#details-modal").classList.add("hidden")));
$("#details-modal").addEventListener("click", (event) => {
  if (event.target === $("#details-modal")) $("#details-modal").classList.add("hidden");
});
$("#player-modal").addEventListener("click", (event) => {
  if (event.target === $("#player-modal")) closePlayer();
});
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    if (!$("#player-modal").classList.contains("hidden")) closePlayer();
    $("#details-modal").classList.add("hidden");
    closeTokenDialog();
  }
  if (event.key === "/" && document.activeElement.tagName !== "INPUT") {
    event.preventDefault();
    $("#search").focus();
  }
});

render();
loadLibrary();
