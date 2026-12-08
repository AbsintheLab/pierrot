package dev

import (
	"fmt"
	"html"
	"net/http"
	"time"
)

func logf(format string, a ...any) {
	fmt.Printf(time.Now().Format("15:04:05")+" "+format+"\n", a...)
}

func writeErrorPage(w http.ResponseWriter, msg string) {
	noStore(w, contentType(".html"))
	w.WriteHeader(http.StatusInternalServerError)
	fmt.Fprintf(w, `<!doctype html><meta charset=UTF-8><title>Pierrot: error</title><pre style="font:14px/1.5 monospace;white-space:pre-wrap">%s</pre>%s`, html.EscapeString(msg), clientTag)
}
