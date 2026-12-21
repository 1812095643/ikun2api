package config

// SetupAssistantConfig maps site-specific roles. An unconfigured site has no assistant.
type SetupAssistantConfig struct {
	GeneralGroupID   int64   `mapstructure:"general_group_id"`
	PreferredGroupID int64   `mapstructure:"preferred_group_id"`
	ImageGroupID     int64   `mapstructure:"image_group_id"`
	ImageRate        float64 `mapstructure:"image_rate"`
	ImageModel       string  `mapstructure:"image_model"`
	TextModel        string  `mapstructure:"text_model"`
}
