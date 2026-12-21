package setupassistant

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/stretchr/testify/require"
)

func specimen(domain string) Settings {
	return Settings{
		SiteName: "测试 " + domain, Frontend: "https://console." + domain + ".invalid/",
		Gateway: "https://api." + domain + ".invalid/gateway/v1/",
		Policy:  config.SetupAssistantConfig{GeneralGroupID: 101, PreferredGroupID: 208, ImageGroupID: 311, ImageRate: 0.3, TextModel: "gpt-7-test", ImageModel: "sample-image-" + domain},
	}
}

func TestSetupAssistantBundle(t *testing.T) {
	for _, domain := range []string{"apple", "lime"} {
		src := specimen(domain)
		if domain == "lime" {
			src.Policy.GeneralGroupID = 40
			src.Policy.PreferredGroupID = 0
			src.Policy.ImageGroupID = 67
			src.Policy.ImageRate = 0.7
		}
		b, err := Build(src)
		require.NoError(t, err)
		again, err := Build(src)
		require.NoError(t, err)
		require.Equal(t, b, again)
		require.Equal(t, "https://api."+domain+".invalid/gateway", b.Profile.Gateway)
		require.Equal(t, strings.TrimSuffix(src.Frontend, "/"), b.Profile.Origin)
		r, err := zip.NewReader(bytes.NewReader(b.Archive), int64(len(b.Archive)))
		require.NoError(t, err)
		require.Len(t, r.File, 5)
		for _, file := range r.File {
			rc, err := file.Open()
			require.NoError(t, err)
			body, err := io.ReadAll(rc)
			require.NoError(t, err)
			require.NoError(t, rc.Close())
			text := string(body)
			require.NotContains(t, text, "@@")
			require.NotContains(t, text, "xinlianai.com")
			require.NotContains(t, text, "0.3")
			require.NotContains(t, text, "倍率")
			switch file.Name {
			case "setup-assistant/SKILL.md":
				require.Contains(t, text, src.SiteName)
				require.Contains(t, text, b.Profile.Origin+"/setup-assistant?from=skill")
			case "setup-assistant/references/codex-prompt.txt":
				require.Equal(t, b.Profile.Prompt, strings.TrimSpace(text))
				require.Contains(t, text, b.Profile.Gateway+"/v1/images/generations")
				require.Contains(t, text, src.Policy.ImageModel)
				require.Equal(t, 1, strings.Count(text, "{{IMAGE_KEY}}"))
			case "setup-assistant/references/clients.md":
				require.Contains(t, text, b.Profile.Gateway+"/v1")
			case "setup-assistant/scripts/setup-mac.sh", "setup-assistant/scripts/setup-windows.ps1":
				require.Contains(t, text, b.Profile.Origin+"/setup-assistant?from=skill&client=$client")
			default:
				t.Fatalf("unexpected archive member %s", file.Name)
			}
		}
		// Optional synthetic deployment files for the isolated browser and desktop tests.
		if dir := os.Getenv("ASSISTANT_TEST_DIR"); dir != "" {
			metadata, err := json.Marshal(b.Profile)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(dir, domain+".zip"), b.Archive, 0600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, domain+".json"), metadata, 0600))
		}
	}
}

func TestSetupAssistantInvalid(t *testing.T) {
	for _, v := range []string{"", "http://unsafe.invalid", "https://user@site.invalid", "https://site.invalid?token=val", "https://site.invalid/#hash", "https://a.invalid/../b", "https://a.invalid/$(date)", "https://a.invalid$HOME", "https://a.invalid/%22", "https://a.invalid:99999"} {
		src := specimen("test")
		src.Frontend = v
		_, err := Build(src)
		require.Error(t, err, v)
		src = specimen("test")
		src.Gateway = v
		_, err = Build(src)
		require.Error(t, err, v)
	}
	for _, mutate := range []func(*Settings){
		func(s *Settings) { s.Policy.ImageGroupID = s.Policy.GeneralGroupID },
		func(s *Settings) { s.Policy.ImageRate = 0 },
		func(s *Settings) { s.Policy.ImageModel = "a\ncommand" },
		func(s *Settings) { s.SiteName = "\nBrand\n# Header" },
		func(s *Settings) { s.Frontend += "unexpected" },
	} {
		src := specimen("test")
		mutate(&src)
		_, err := Build(src)
		require.Error(t, err)
	}
}
