package service

import (
	_ "embed"
	"net/http"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const DefaultOpenAIRequestTimezone = "Asia/Singapore"
const openAIRequestTimezoneInherit = "inherit"
const (
	openAIRequestTimezoneExtraKey         = "openai_request_timezone"
	openAIRequestTimezoneModeExtraKey     = "openai_request_timezone_mode"
	openAIRequestCountryExtraKey          = "openai_request_country"
	openAIRequestCountryModeExtraKey      = "openai_request_country_mode"
	openAIRequestLocalePreserve           = "preserve"
	openAIRequestLocaleOmit               = "omit"
	openAIRequestLocaleOverride           = "override"
	openAIRequestCountryOverrideIfPresent = "override_if_present"
)

// ISO 3166-1 assigned alpha-2 codes. XX explicitly represents an unknown country.
const openAIRequestCountryCodes = " AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW XX "

func isAllowedOpenAIRequestCountry(country string) bool {
	return len(country) == 2 && strings.Contains(openAIRequestCountryCodes, " "+country+" ")
}

func ValidateOpenAIRequestTimezoneExtra(platform string, extra map[string]any) error {
	if err := ValidateClaudeRequestTimezoneExtra(platform, extra); err != nil {
		return infraerrors.New(http.StatusBadRequest, "INVALID_CLAUDE_REQUEST_TIMEZONE", err.Error())
	}
	for _, setting := range []struct {
		modeKey, valueKey, code string
		allowed                 func(string) bool
	}{
		{openAIRequestTimezoneModeExtraKey, openAIRequestTimezoneExtraKey, "INVALID_OPENAI_REQUEST_TIMEZONE", isAllowedOpenAIRequestTimezone},
		{openAIRequestCountryModeExtraKey, openAIRequestCountryExtraKey, "INVALID_OPENAI_REQUEST_COUNTRY", isAllowedOpenAIRequestCountry},
	} {
		mode := ""
		if raw, exists := extra[setting.modeKey]; exists {
			var ok bool
			mode, ok = raw.(string)
			validMode := mode == requestLocaleProxy || (setting.modeKey == openAIRequestTimezoneModeExtraKey && mode == openAIRequestTimezoneInherit) || mode == openAIRequestLocalePreserve || mode == openAIRequestLocaleOmit || mode == openAIRequestLocaleOverride || (setting.modeKey == openAIRequestCountryModeExtraKey && mode == openAIRequestCountryOverrideIfPresent)
			if !ok || !validMode || platform != PlatformOpenAI {
				return infraerrors.New(http.StatusBadRequest, setting.code, setting.modeKey+" must be a supported locale mode for an OpenAI account")
			}
		}
		value := ""
		if raw := extra[setting.valueKey]; raw != nil {
			var ok bool
			value, ok = raw.(string)
			if !ok || (value != "" && (!setting.allowed(value) || platform != PlatformOpenAI)) {
				return infraerrors.New(http.StatusBadRequest, setting.code, setting.valueKey+" must be a supported value for an OpenAI account")
			}
		}
		if (mode == openAIRequestLocaleOverride || mode == openAIRequestCountryOverrideIfPresent) && !setting.allowed(value) {
			return infraerrors.New(http.StatusBadRequest, setting.code, setting.valueKey+" is required when mode is "+mode)
		}
	}
	return nil
}

//go:embed openai_request_timezones.txt
var openAIRequestTimezoneNames string

var openAIRequestTimezoneOptions = strings.Fields(openAIRequestTimezoneNames)
var openAIRequestTimezoneAllowed = func() map[string]struct{} {
	allowed := make(map[string]struct{}, len(openAIRequestTimezoneOptions))
	for _, name := range openAIRequestTimezoneOptions {
		allowed[name] = struct{}{}
	}
	return allowed
}()

func OpenAIRequestTimezoneOptions() []string {
	options := append([]string(nil), openAIRequestTimezoneOptions...)
	sort.Strings(options)
	return options
}

func isAllowedOpenAIRequestTimezone(name string) bool {
	if _, ok := openAIRequestTimezoneAllowed[name]; !ok {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

func (account *Account) OpenAIRequestTimezone() string {
	if account != nil && account.IsOpenAI() {
		if name := account.getExtraString(openAIRequestTimezoneExtraKey); isAllowedOpenAIRequestTimezone(name) {
			return name
		}
	}
	return DefaultOpenAIRequestTimezone
}
func (account *Account) openAIRequestCountryPolicy() (string, string) {
	// request_country belongs to the Codex envelope, not the public Responses API.
	if account != nil && account.IsOpenAIApiKey() {
		return openAIRequestLocaleOmit, ""
	}
	if !account.IsOpenAIOAuthLike() {
		return openAIRequestLocalePreserve, ""
	}
	mode := account.getExtraString(openAIRequestCountryModeExtraKey)
	country := account.getExtraString(openAIRequestCountryExtraKey)
	if mode == openAIRequestLocaleOmit {
		return mode, ""
	}
	if (mode == openAIRequestLocaleOverride || mode == openAIRequestCountryOverrideIfPresent) && isAllowedOpenAIRequestCountry(country) {
		return mode, country
	}
	return openAIRequestLocalePreserve, ""
}

func (a *Account) hasExplicitOpenAILocale() bool {
	if a == nil || !a.IsOpenAIOAuthLike() {
		return false
	}
	_, tz := a.Extra[openAIRequestTimezoneModeExtraKey]
	_, country := a.Extra[openAIRequestCountryModeExtraKey]
	return tz || country
}
