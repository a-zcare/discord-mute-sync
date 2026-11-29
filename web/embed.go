package web

import (
	"embed"
	"net/http"
)

//go:embed index.html app.js
var files embed.FS

var Handler = http.FileServerFS(files)
