// Package config loads runtime configuration from environment variables.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr            string        // listen address, e.g. ":8080"
	DataDir         string        // database, cache and downloads
	LibraryDir      string        // optional folder with local manga (CBZ/ZIP/folders)
	SourcesDir      string        // extra JSON sources
	UpdateEvery     time.Duration // library update check interval (0 disables)
	CacheMaxMB      int64         // max size of the image cache
	DefaultLangs    []string      // default chapter languages for new users
	DownloadWorkers int
	HTTPSHost       string // public HTTPS hostname behind the reverse proxy
	SecureCookie    bool   // force the Secure flag on cookies (behind HTTPS proxy)
	SuwayomiURL     string // optional: bridge to a Suwayomi-Server, e.g. http://127.0.0.1:4567
	SuwayomiAuth    string // optional "user:password" when Suwayomi has basic auth
	EngineURL       string // motor propio de extensiones (reemplaza al puente Suwayomi), e.g. http://127.0.0.1:4570
	SMTPHost        string // optional: outgoing mail server for e-mail verification
	SMTPPort        int
	SMTPUser        string
	SMTPPass        string
	SMTPFrom        string   // sender address, defaults to SMTPUser
	AdminEmails     []string // verified accounts with these e-mails are always administrators and cannot be deleted
	PublicURL       string   // base URL used in e-mail links, e.g. https://mg.example.com
}

func Load() Config {
	return Config{
		Addr:            get("MANGAKU_ADDR", ":8080"),
		DataDir:         get("MANGAKU_DATA", "./data"),
		LibraryDir:      get("MANGAKU_LIBRARY", ""),
		SourcesDir:      get("MANGAKU_SOURCES", "./sources"),
		UpdateEvery:     time.Duration(getInt("MANGAKU_UPDATE_MINUTES", getInt("MANGAKU_UPDATE_HOURS", 6)*60)) * time.Minute,
		CacheMaxMB:      int64(getInt("MANGAKU_CACHE_MB", 2048)),
		DefaultLangs:    split(get("MANGAKU_LANGS", "en,es")),
		DownloadWorkers: getInt("MANGAKU_DOWNLOAD_WORKERS", 2),
		HTTPSHost:       get("MANGAKU_HTTPS_HOST", ""),
		SecureCookie:    get("MANGAKU_SECURE_COOKIE", "") == "1",
		SuwayomiURL:     get("MANGAKU_SUWAYOMI", ""),
		SuwayomiAuth:    get("MANGAKU_SUWAYOMI_AUTH", ""),
		EngineURL:       get("MANGAKU_ENGINE", ""),
		SMTPHost:        get("MANGAKU_SMTP_HOST", ""),
		SMTPPort:        getInt("MANGAKU_SMTP_PORT", 587),
		SMTPUser:        get("MANGAKU_SMTP_USER", ""),
		SMTPPass:        get("MANGAKU_SMTP_PASS", ""),
		SMTPFrom:        get("MANGAKU_SMTP_FROM", ""),
		AdminEmails:     lower(split(get("MANGAKU_ADMIN_EMAILS", ""))),
		PublicURL:       strings.TrimRight(get("MANGAKU_PUBLIC_URL", ""), "/"),
	}
}

func get(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func getInt(k string, def int) int {
	if v, err := strconv.Atoi(get(k, "")); err == nil && v >= 0 {
		return v
	}
	return def
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func lower(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
			out = append(out, v)
		}
	}
	return out
}
