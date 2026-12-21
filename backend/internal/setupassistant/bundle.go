// Package setupassistant renders the deployment's browser flow and desktop package
// from one allowlisted snapshot. No user credentials are part of this snapshot.
package setupassistant

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/config"
)

//go:embed templates
var templates embed.FS

type Settings struct {
	SiteName string
	Frontend string
	Gateway  string
	Policy   config.SetupAssistantConfig
}

type Profile struct {
	Enabled        bool    `json:"enabled"`
	SiteName       string  `json:"site_name"`
	Origin         string  `json:"origin"`
	Gateway        string  `json:"gateway"`
	GeneralGroup   int64   `json:"general_group_id"`
	PreferredGroup int64   `json:"preferred_group_id"`
	ImageGroup     int64   `json:"image_group_id"`
	ImageRate      float64 `json:"image_rate"`
	TextModel      string  `json:"text_model"`
	Prompt         string  `json:"prompt"`
	Revision       string  `json:"revision"`
}

type Bundle struct {
	Source  Settings
	Profile Profile
	Archive []byte
}

var (
	modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./:-]{0,127}$`)
	// These values go into links, Markdown and quoted launch commands. Only the
	// validated HTTPS origin (never a path, query or a request host) goes to scripts.
	hostPattern = regexp.MustCompile(`^[a-zA-Z0-9.-]+(:[0-9]{1,5})?$`)
	pathPattern = regexp.MustCompile(`^(/[a-zA-Z0-9._~-]+)*$`)
)

func base(value string, site bool) (string, error) {
	raw := strings.TrimRight(strings.TrimSpace(value), "/")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || !hostPattern.MatchString(u.Host) ||
		strings.ContainsAny(raw, "#?%") || !pathPattern.MatchString(u.Path) || (site && u.Path != "") || (u.Path != "" && u.JoinPath().Path != u.Path) {
		return "", errors.New("setup assistant requires a valid HTTPS site origin and API base URL")
	}
	if port := u.Port(); port != "" {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 {
			return "", errors.New("invalid setup assistant port")
		}
		if n == 443 {
			u.Host = u.Hostname()
		}
	}
	u.Host = strings.ToLower(u.Host)
	if !site && strings.HasSuffix(strings.ToLower(u.Path), "/v1") {
		u.Path = u.Path[:len(u.Path)-3]
	}
	return u.String(), nil
}

func Build(src Settings) (*Bundle, error) {
	origin, err := base(src.Frontend, true)
	if err != nil {
		return nil, err
	}
	gateway, err := base(src.Gateway, false)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(src.SiteName)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		strings.ContainsAny(name, "<>[]{}`") || strings.Contains(name, "@@") || strings.ContainsAny(name, "\u2028\u2029") {
		return nil, errors.New("invalid setup assistant site name")
	}
	p := src.Policy
	if p.GeneralGroupID <= 0 || p.PreferredGroupID < 0 || p.ImageGroupID <= 0 || p.ImageGroupID == p.GeneralGroupID ||
		p.PreferredGroupID == p.ImageGroupID || p.PreferredGroupID == p.GeneralGroupID ||
		p.ImageRate <= 0 || math.IsNaN(p.ImageRate) || math.IsInf(p.ImageRate, 0) ||
		!modelPattern.MatchString(p.ImageModel) || p.TextModel != "" && !modelPattern.MatchString(p.TextModel) {
		return nil, errors.New("invalid setup assistant group, image rate or model mapping")
	}
	profile := Profile{Enabled: true, SiteName: name, Origin: origin, Gateway: gateway, GeneralGroup: p.GeneralGroupID,
		PreferredGroup: p.PreferredGroupID, ImageGroup: p.ImageGroupID, ImageRate: p.ImageRate, TextModel: p.TextModel}
	render := strings.NewReplacer("@@SITE@@", name, "@@ORIGIN@@", origin, "@@START@@", origin+"/setup-assistant?from=skill", "@@API@@", gateway, "@@IMAGE_MODEL@@", p.ImageModel)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, path := range []string{"SKILL.md", "references/clients.md", "references/codex-prompt.txt", "scripts/setup-mac.sh", "scripts/setup-windows.ps1"} {
		raw, err := templates.ReadFile("templates/" + path)
		if err != nil {
			return nil, err
		}
		body := render.Replace(string(raw))
		if strings.Contains(body, "@@") {
			return nil, errors.New("unresolved setup assistant variable")
		}
		if path == "references/codex-prompt.txt" {
			profile.Prompt = strings.TrimSpace(body)
		}
		header := &zip.FileHeader{Name: "setup-assistant/" + path, Method: zip.Deflate}
		header.SetMode(0644)
		if strings.HasSuffix(path, ".sh") {
			header.SetMode(0755)
		}
		dst, err := w.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err = dst.Write([]byte(body)); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	metadata, err := json.Marshal(profile)
	if err != nil {
		return nil, err
	}
	profile.Revision = fmt.Sprintf("%x", sha256.Sum256(append(metadata, buf.Bytes()...)))
	return &Bundle{Source: src, Profile: profile, Archive: buf.Bytes()}, nil
}
