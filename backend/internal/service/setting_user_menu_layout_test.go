//go:build unit

package service

import "testing"

func TestUserMenuLayoutValidation(t *testing.T) {
	parsed := ParseUserMenuLayout(`[{"id":"tools","label":" 工具 ","items":["/model-square","/custom/test"]},{"id":"workspace","items":["/keys"]}]`)
	if len(parsed) != 2 || parsed[0].Label != "工具" || parsed[0].Items[0] != "/model-square" || parsed[1].ID != "workspace" {
		t.Fatalf("unexpected menu layout: %#v", parsed)
	}

	tests := map[string][]UserMenuGroup{
		"duplicate section": {{ID: "tools"}, {ID: "tools"}},
		"duplicate route":   {{ID: "tools", Items: []string{"/keys"}}, {ID: "work", Items: []string{"/keys"}}},
		"administration":    {{ID: "tools", Items: []string{"/admin/users"}}},
		"external route":    {{ID: "tools", Items: []string{"//example.test/keys"}}},
		"bad label":         {{ID: "tools", Label: "one\ntwo"}},
	}
	for name, groups := range tests {
		t.Run(name, func(t *testing.T) {
			if ValidateUserMenuLayout(groups) == nil {
				t.Fatal("invalid layout was accepted")
			}
		})
	}
	if result := ParseUserMenuLayout(`[{"id":"tools","items":["/admin/keys"]}]`); result == nil || len(result) != 0 {
		t.Fatalf("invalid persisted layout must fall back to empty array: %#v", result)
	}
}
