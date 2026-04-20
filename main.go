package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
)

const slackBase = "https://slack.com"

// Hop-by-hop headers that should not be forwarded
var hopHeaders = map[string]bool{
	"Connection":          true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailers":            true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
}

func relay(w http.ResponseWriter, r *http.Request) {
	targetURL := slackBase + r.URL.Path
	if r.URL.RawQuery != "" {
		targetURL += "?" + r.URL.RawQuery
	}

	log.Printf("[>] %s %s", r.Method, targetURL)

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusInternalServerError)
		return
	}
	defer r.Body.Close()

	req, err := http.NewRequest(r.Method, targetURL, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "failed to create request", http.StatusInternalServerError)
		return
	}

	// Forward headers, skip hop-by-hop
	for key, values := range r.Header {
		if hopHeaders[key] {
			continue
		}
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	// Explicitly set Host to slack.com so Slack accepts the request
	req.Host = "slack.com"

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "failed to reach slack: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Forward response headers back, skip hop-by-hop
	for key, values := range resp.Header {
		if hopHeaders[key] {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)

	log.Printf("[<] %d %s", resp.StatusCode, r.URL.Path)
}

func main() {
	port := flag.String("p", "8080", "Port to listen on")
	flag.Parse()

	http.HandleFunc("/", relay)
	fmt.Printf("[*] Slack relay listening on port %s\n", *port)
	fmt.Printf("[*] Forwarding all requests to %s\n", slackBase)
	log.Fatal(http.ListenAndServe(":"+*port, nil))
}
