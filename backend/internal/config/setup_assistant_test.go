package config

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSetupAssistantFromEnvironment(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("SETUP_ASSISTANT_GENERAL_GROUP_ID", "91")
	t.Setenv("SETUP_ASSISTANT_PREFERRED_GROUP_ID", "92")
	t.Setenv("SETUP_ASSISTANT_IMAGE_GROUP_ID", "93")
	t.Setenv("SETUP_ASSISTANT_IMAGE_RATE", "0.7")
	t.Setenv("SETUP_ASSISTANT_IMAGE_MODEL", "image-test")
	t.Setenv("SETUP_ASSISTANT_TEXT_MODEL", "text-test")
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, SetupAssistantConfig{GeneralGroupID: 91, PreferredGroupID: 92, ImageGroupID: 93, ImageRate: 0.7, ImageModel: "image-test", TextModel: "text-test"}, cfg.SetupAssistant)
}
