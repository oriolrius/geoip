package api

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	texttemplate "text/template"
	"time"
)

//go:embed templates/home.md templates/home.html
var templateFS embed.FS

var (
	homeMD   = texttemplate.Must(texttemplate.ParseFS(templateFS, "templates/home.md"))
	homeHTML = htmltemplate.Must(htmltemplate.ParseFS(templateFS, "templates/home.html"))
	// A Host header we are willing to print back (name or address, optional port).
	validHost = regexp.MustCompile(`^[A-Za-z0-9.\-]+(:[0-9]{1,5})?$|^\[[0-9A-Fa-f:.]+\](:[0-9]{1,5})?$`)
)

type homeData struct {
	Base, Host, Version, Built, Age, Me, MeCountry string
}

// wantsMarkdown decides the format of the home page. HTML only for clients
// that ask for it (browsers); Markdown for everybody else (curl, scripts, AI
// agents), and when text/markdown is listed explicitly and ranks at least as
// high as text/html. ?format=md|html wins over the Accept header.
func wantsMarkdown(r *http.Request) bool {
	switch strings.ToLower(r.URL.Query().Get("format")) {
	case "md", "markdown", "text":
		return true
	case "html":
		return false
	}
	type entry struct {
		q     float64
		order int
	}
	seen := map[string]entry{}
	for i, part := range strings.Split(r.Header.Get("Accept"), ",") {
		mt, params, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err != nil {
			continue
		}
		q := 1.0
		if v, ok := params["q"]; ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q = f
			}
		}
		if _, dup := seen[mt]; !dup {
			seen[mt] = entry{q, i}
		}
	}
	html, hasHTML := seen["text/html"]
	md, hasMD := seen["text/markdown"]
	switch {
	case hasMD && md.q > 0 && (!hasHTML || md.q > html.q || (md.q == html.q && md.order < html.order)):
		return true
	case hasHTML && html.q > 0:
		return false
	default:
		return true
	}
}

func (h *handler) baseURL(r *http.Request) (base, host string) {
	if h.PublicURL != "" {
		base = strings.TrimRight(h.PublicURL, "/")
		host = strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
		return base, host
	}
	host = r.Host
	if !validHost.MatchString(host) {
		host = "localhost"
	}
	scheme := "http"
	if r.TLS != nil || (h.Clients != nil && h.Clients.FromTrustedProxy(r) &&
		strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")) {
		scheme = "https"
	}
	return scheme + "://" + host, host
}

func humanAge(d time.Duration) string {
	switch {
	case d < 0:
		return ""
	case d < 2*time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " min"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " h"
	default:
		return strconv.Itoa(int(d.Hours()/24)) + " days"
	}
}

func (h *handler) homeData(r *http.Request) homeData {
	d := homeData{Version: h.Version, Built: "not loaded"}
	d.Base, d.Host = h.baseURL(r)
	if s := h.City.Current(); s != nil {
		d.Built = s.Built.Format("2006-01-02")
		d.Age = humanAge(h.Now().Sub(s.Built))
	}
	if h.Clients != nil {
		if a, err := h.Clients.ClientIP(r); err == nil && a.IsGlobalUnicast() && !a.IsPrivate() {
			d.Me = a.String()
			if c, err := h.lookupCity(a); err == nil && c.Country.ISOCode != "" {
				d.MeCountry = c.Country.ISOCode
				if n := c.Country.Names.English; n != "" {
					d.MeCountry = n + ", " + c.Country.ISOCode
				}
			}
		}
	}
	return d
}

// home serves the usage page on "/" (and "/llms.txt" as Markdown).
func (h *handler) home(w http.ResponseWriter, r *http.Request) {
	md := r.URL.Path == "/llms.txt" || wantsMarkdown(r)
	var buf bytes.Buffer
	var err error
	if md {
		err = homeMD.Execute(&buf, h.homeData(r))
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	} else {
		err = homeHTML.Execute(&buf, h.homeData(r))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	}
	if err != nil {
		h.Log.Error("render home page", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Add("Vary", "Accept")
	// The page shows the caller's address: never share it in a cache.
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodHead {
		_, _ = w.Write(buf.Bytes())
	}
}

// root keeps the legacy "/?ip=…" lookup and shows the usage page otherwise.
func (h *handler) root(w http.ResponseWriter, r *http.Request) {
	if _, ok := r.URL.Query()["ip"]; ok {
		h.legacyIP(w, r)
		return
	}
	h.home(w, r)
}
