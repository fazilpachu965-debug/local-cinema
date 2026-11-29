const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");

const assets = new Map([
  ["/", ["index.html", "text/html; charset=utf-8"]],
  ["/index.html", ["index.html", "text/html; charset=utf-8"]],
  ["/style.css", ["style.css", "text/css; charset=utf-8"]],
  ["/app.js", ["app.js", "text/javascript; charset=utf-8"]],
  ["/tmdb-logo.svg", ["tmdb-logo.svg", "image/svg+xml"]],
]);

http.createServer((request, response) => {
  const asset = assets.get(new URL(request.url, "http://localhost").pathname);
  if (!asset) {
    response.writeHead(404);
    response.end("Not found");
    return;
  }
  response.writeHead(200, { "Content-Type": asset[1], "Cache-Control": "no-store" });
  fs.createReadStream(path.join(__dirname, asset[0])).pipe(response);
}).listen(34116, "127.0.0.1", () => {
  console.log("Local Cinema frontend listening on http://127.0.0.1:34116");
});
