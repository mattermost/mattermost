// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Masterminds/semver/v3"
	"github.com/goccy/go-yaml"
	"github.com/pkg/errors"
)

type PluginOption struct {
	// The display name for the option.
	DisplayName string `json:"display_name" yaml:"display_name"`

	// The string value for the option.
	Value string `json:"value" yaml:"value"`
}

type PluginSettingType int

const (
	Bool PluginSettingType = iota
	Dropdown
	Generated
	Radio
	Text
	LongText
	Number
	Username
	Custom
)

type PluginSetting struct {
	// The key that the setting will be assigned to in the configuration file.
	Key string `json:"key" yaml:"key"`

	// The display name for the setting.
	DisplayName string `json:"display_name" yaml:"display_name"`

	// The type of the setting.
	//
	// "bool" will result in a boolean true or false setting.
	//
	// "dropdown" will result in a string setting that allows the user to select from a list of
	// pre-defined options.
	//
	// "generated" will result in a string setting that is set to a random, cryptographically secure
	// string.
	//
	// "radio" will result in a string setting that allows the user to select from a short selection
	// of pre-defined options.
	//
	// "text" will result in a string setting that can be typed in manually.
	//
	// "longtext" will result in a multi line string that can be typed in manually.
	//
	// "number" will result in integer setting that can be typed in manually.
	//
	// "username" will result in a text setting that will autocomplete to a username.
	//
	// "custom" will result in a custom defined setting and will load the custom component registered for the Web App System Console.
	Type string `json:"type" yaml:"type"`

	// The help text to display to the user. Supports Markdown formatting.
	HelpText string `json:"help_text" yaml:"help_text"`

	// The help text to display alongside the "Regenerate" button for settings of the "generated" type.
	RegenerateHelpText string `json:"regenerate_help_text,omitempty" yaml:"regenerate_help_text,omitempty"`

	// The placeholder to display for "generated", "text", "longtext", "number" and "username" types when blank.
	Placeholder string `json:"placeholder" yaml:"placeholder"`

	// The default value of the setting.
	Default any `json:"default" yaml:"default"`

	// For "radio" or "dropdown" settings, this is the list of pre-defined options that the user can choose
	// from.
	Options []*PluginOption `json:"options,omitempty" yaml:"options,omitempty"`

	// The intended hosting environment for this plugin setting. Can be "cloud" or "on-prem".  When this field is set,
	// and the opposite environment is running the plugin, the setting will be hidden in the admin console UI.
	// Note that this functionality is entirely client-side, so the plugin needs to handle the case of invalid submissions.
	Hosting string `json:"hosting"`

	// If true, the setting is sanitized before showing it in the System Console or returning it via the API.
	// This is useful for settings that contain sensitive information.
	Secret bool `json:"secret"`
}

type PluginSettingsSection struct {
	// A unique identifier for this section.
	Key string `json:"key" yaml:"key"`

	// Optional text to display as section title.
	Title string `json:"title" yaml:"title"`

	// Optional text to display as section subtitle.
	Subtitle string `json:"subtitle" yaml:"subtitle"`

	// A list of setting definitions to display inside the section.
	Settings []*PluginSetting `json:"settings" yaml:"settings"`

	// Optional text to display above the settings. Supports Markdown formatting.
	Header string `json:"header" yaml:"header"`

	// Optional text to display below the settings. Supports Markdown formatting.
	Footer string `json:"footer" yaml:"footer"`

	// If true, the section will load the custom component registered using `registry.registerAdminConsoleCustomSection`
	Custom bool `json:"custom" yaml:"custom"`

	// If true and Custom = true, the settings defined under this section will still render as fallback (unless the individual setting is type 'custom') when the plugin is disabled.
	Fallback bool `json:"fallback" yaml:"fallback"`
}

type PluginSettingsSchema struct {
	// Optional text to display above the settings. Supports Markdown formatting.
	Header string `json:"header" yaml:"header"`

	// Optional text to display below the settings. Supports Markdown formatting.
	Footer string `json:"footer" yaml:"footer"`

	// A list of setting definitions.
	Settings []*PluginSetting `json:"settings" yaml:"settings"`

	// A list of settings section definitions.
	Sections []*PluginSettingsSection `json:"sections" yaml:"sections"`
}

// The plugin manifest defines the metadata required to load and present your plugin. The manifest
// file should be named plugin.json or plugin.yaml and placed in the top of your
// plugin bundle.
//
// Example plugin.json:
//
//	{
//	  "id": "com.mycompany.myplugin",
//	  "name": "My Plugin",
//	  "description": "This is my plugin",
//	  "homepage_url": "https://example.com",
//	  "support_url": "https://example.com/support",
//	  "release_notes_url": "https://example.com/releases/v0.0.1",
//	  "icon_path": "assets/logo.svg",
//	  "version": "0.1.0",
//	  "min_server_version": "5.6.0",
//	  "server": {
//	    "executables": {
//	      "linux-amd64": "server/dist/plugin-linux-amd64",
//	      "darwin-amd64": "server/dist/plugin-darwin-amd64",
//	      "windows-amd64": "server/dist/plugin-windows-amd64.exe"
//	    }
//	  },
//	  "webapp": {
//	      "bundle_path": "webapp/dist/main.js"
//	  },
//	  "settings_schema": {
//	    "header": "Some header text",
//	    "footer": "Some footer text",
//	    "settings": [{
//	      "key": "someKey",
//	      "display_name": "Enable Extra Feature",
//	      "type": "bool",
//	      "help_text": "When true, an extra feature will be enabled!",
//	      "default": "false"
//	    }]
//	  },
//	  "props": {
//	    "someKey": "someData"
//	  }
//	}
type Manifest struct {
	// The id is a globally unique identifier that represents your plugin. Ids must be at least
	// 3 characters, at most 190 characters and must match ^[a-zA-Z0-9-_\.]+$.
	// Reverse-DNS notation using a name you control is a good option, e.g. "com.mycompany.myplugin".
	Id string `json:"id" yaml:"id"`

	// The name to be displayed for the plugin.
	Name string `json:"name" yaml:"name"`

	// A description of what your plugin is and does.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// HomepageURL is an optional link to learn more about the plugin.
	HomepageURL string `json:"homepage_url,omitempty" yaml:"homepage_url,omitempty"`

	// SupportURL is an optional URL where plugin issues can be reported.
	SupportURL string `json:"support_url,omitempty" yaml:"support_url,omitempty"`

	// ReleaseNotesURL is an optional URL where a changelog for the release can be found.
	ReleaseNotesURL string `json:"release_notes_url,omitempty" yaml:"release_notes_url,omitempty"`

	// A relative file path in the bundle that points to the plugins svg icon for use with the Plugin Marketplace.
	// This should be relative to the root of your bundle and the location of the manifest file. Bitmap image formats are not supported.
	IconPath string `json:"icon_path,omitempty" yaml:"icon_path,omitempty"`

	// A version number for your plugin. Semantic versioning is recommended: http://semver.org
	Version string `json:"version" yaml:"version"`

	// The minimum Mattermost server version required for your plugin.
	//
	// Minimum server version: 5.6
	MinServerVersion string `json:"min_server_version,omitempty" yaml:"min_server_version,omitempty"`

	// RequiredAddOn names the add-on the server license must grant before this plugin
	// can be enabled or activated, matched case-insensitively against License.AddOns.
	//
	// Minimum server version: 12.0
	RequiredAddOn string `json:"required_add_on,omitempty" yaml:"required_add_on,omitempty"`

	// Server defines the server-side portion of your plugin.
	Server *ManifestServer `json:"server,omitempty" yaml:"server,omitempty"`

	// If your plugin extends the web app, you'll need to define webapp.
	Webapp *ManifestWebapp `json:"webapp,omitempty" yaml:"webapp,omitempty"`

	// To allow administrators to configure your plugin via the Mattermost system console, you can
	// provide your settings schema.
	SettingsSchema *PluginSettingsSchema `json:"settings_schema,omitempty" yaml:"settings_schema,omitempty"`

	// Plugins can store any kind of data in Props to allow other plugins to use it.
	Props map[string]any `json:"props,omitempty" yaml:"props,omitempty"`

	// ProtocolVersion selects the Plugin v2 protocol when >= 2. Omitted or 1 denotes v1.
	ProtocolVersion int `json:"protocol_version,omitempty" yaml:"protocol_version,omitempty"`

	// Runtime optionally names the plugin runtime ("go-plugin", "runner", or "native").
	Runtime string `json:"runtime,omitempty" yaml:"runtime,omitempty"`

	// Permissions declares Plugin v2 Gateway API scopes, filestore prefixes, and quotas.
	Permissions *ManifestPermissions `json:"permissions,omitempty" yaml:"permissions,omitempty"`

	// Hooks optionally declares the v2 hook methods implemented by this plugin for capability discovery.
	Hooks []string `json:"hooks,omitempty" yaml:"hooks,omitempty"`
}

// ManifestPermissions declares the capabilities requested by a Plugin v2 manifest.
type ManifestPermissions struct {
	APIScopes                []string `json:"api_scopes,omitempty" yaml:"api_scopes,omitempty"`
	AllowedFilestorePrefixes []string `json:"allowed_filestore_prefixes,omitempty" yaml:"allowed_filestore_prefixes,omitempty"`
	DeclaredCommandTriggers  []string `json:"declared_command_triggers,omitempty" yaml:"declared_command_triggers,omitempty"`
	QPSLimit                 int      `json:"qps_limit,omitempty" yaml:"qps_limit,omitempty"`
	// DatabaseAccess is empty for no direct database access, or "all_tables" for full access to the
	// whole Mattermost database.
	DatabaseAccess string `json:"database_access,omitempty" yaml:"database_access,omitempty"`
	Privileged     bool   `json:"privileged,omitempty" yaml:"privileged,omitempty"`
	// HookFailPolicies maps OnSAMLLogin and ConfigurationWillBeSaved to what happens when the
	// plugin does not answer: "fail_closed" (the default) blocks the login or the save, "fail_open"
	// lets it through.
	HookFailPolicies map[string]string `json:"hook_fail_policies,omitempty" yaml:"hook_fail_policies,omitempty"`
	// EgressHosts lists the public hosts a plugin in its own pod may reach on ports 80 and 443:
	// "api.example.com", "*.example.com" for all names below it, or "*" for every public host.
	EgressHosts []string `json:"egress_hosts,omitempty" yaml:"egress_hosts,omitempty"`
	// CoreMetrics lets a plugin in its own pod reach Mattermost's metrics port.
	CoreMetrics bool `json:"core_metrics,omitempty" yaml:"core_metrics,omitempty"`

	// Justifications explains why the plugin needs each permission. System admins read it before approving.
	// Keys are an API scope, "database_access", "egress_hosts", "core_metrics", "fail_closed" or
	// "hook:<HookName>".
	Justifications map[string]string `json:"justifications,omitempty" yaml:"justifications,omitempty"`
}

const (
	HookFailClosed = "fail_closed"
	HookFailOpen   = "fail_open"
)

// HookFailsClosed reports whether a hook blocks, by default, when a v2 plugin does not answer.
func HookFailsClosed(hookName string) bool {
	return hookName == "OnSAMLLogin" || hookName == "ConfigurationWillBeSaved"
}

// ValidateHookFailPolicies checks the policies of a plugin that declares hooks.
func ValidateHookFailPolicies(policies map[string]string, hooks []string) error {
	for hook, policy := range policies {
		if !HookFailsClosed(hook) {
			return fmt.Errorf("hook_fail_policies: %q has no fail policy", hook)
		}
		if policy != HookFailOpen && policy != HookFailClosed {
			return fmt.Errorf("hook_fail_policies: invalid policy %q for %s", policy, hook)
		}
		if !slices.Contains(hooks, hook) {
			return fmt.Errorf("hook_fail_policies: %s is not in hooks", hook)
		}
	}
	return nil
}

var (
	egressHostRegexp = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
	// Only a cluster admin can open private addresses.
	privateHostSuffixes = []string{".internal", ".local", ".localhost", ".svc"}
)

// ValidateEgressHosts checks that each entry is a public host name, a wildcard below a domain or "*".
func ValidateEgressHosts(hosts []string) error {
	for _, host := range hosts {
		if host == "*" {
			continue
		}
		if len(host) > 253 || !egressHostRegexp.MatchString(host) {
			return fmt.Errorf(`egress_hosts: %q is not a lowercase host name, "*.<domain>" or "*"`, host)
		}
		if slices.ContainsFunc(privateHostSuffixes, func(suffix string) bool { return strings.HasSuffix(host, suffix) }) {
			return fmt.Errorf("egress_hosts: %q is not a public host", host)
		}
	}
	return nil
}

const (
	PluginJustificationMinRunes = 10
	PluginJustificationMaxRunes = 300
)

// ValidateJustifications checks the format of each justification. It does not know which
// permissions need one, because that depends on the server's risk registry.
func (p *ManifestPermissions) ValidateJustifications() error {
	if p == nil {
		return nil
	}
	for _, key := range slices.Sorted(maps.Keys(p.Justifications)) {
		text := strings.TrimSpace(p.Justifications[key])
		if !utf8.ValidString(text) {
			return fmt.Errorf("justification for %q is not valid UTF-8", key)
		}
		if n := utf8.RuneCountInString(text); n < PluginJustificationMinRunes || n > PluginJustificationMaxRunes {
			return fmt.Errorf("justification for %q must have %d to %d characters", key, PluginJustificationMinRunes, PluginJustificationMaxRunes)
		}
		// Control and format characters (line breaks, zero-width, text direction) can make
		// the text an admin reads differ from the text that is stored.
		if i := strings.IndexFunc(text, func(r rune) bool {
			return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
		}); i >= 0 {
			return fmt.Errorf("justification for %q must be one line of plain text", key)
		}
	}
	return nil
}

// IsV2 reports whether the manifest declares a native Plugin v2 plugin.
func (m *Manifest) IsV2() bool {
	if m == nil {
		return false
	}
	return m.ProtocolVersion >= 2 || strings.EqualFold(strings.TrimSpace(m.Runtime), "native")
}

// DeclaredSecretKeys returns all settings_schema keys marked secret: true.
func (m *Manifest) DeclaredSecretKeys() []string {
	if m == nil || m.SettingsSchema == nil {
		return nil
	}
	var keys []string
	for _, s := range m.SettingsSchema.Settings {
		if s != nil && s.Secret && strings.TrimSpace(s.Key) != "" {
			keys = append(keys, s.Key)
		}
	}
	for _, sec := range m.SettingsSchema.Sections {
		if sec == nil {
			continue
		}
		for _, s := range sec.Settings {
			if s != nil && s.Secret && strings.TrimSpace(s.Key) != "" {
				keys = append(keys, s.Key)
			}
		}
	}
	return keys
}

type ManifestServer struct {
	// Executables are the paths to your executable binaries, specifying multiple entry
	// points for different platforms when bundled together in a single plugin.
	Executables map[string]string `json:"executables,omitempty" yaml:"executables,omitempty"`

	// Executable is the path to your executable binary. This should be relative to the root
	// of your bundle and the location of the manifest file.
	//
	// On Windows, this file must have a ".exe" extension.
	//
	// If your plugin is compiled for multiple platforms, consider bundling them together
	// and using the Executables field instead.
	Executable string `json:"executable" yaml:"executable"`
}

type ManifestWebapp struct {
	// The path to your webapp bundle. This should be relative to the root of your bundle and the
	// location of the manifest file.
	BundlePath string `json:"bundle_path" yaml:"bundle_path"`

	// PreAuth indicates the webapp bundle must also be delivered to unauthenticated clients, such
	// as the login page. When PluginSettings.RestrictUnauthenticatedWebappPlugins is enabled, only
	// plugins setting this field are exposed to clients without a session.
	PreAuth bool `json:"pre_auth,omitempty" yaml:"pre_auth,omitempty"`

	// BundleHash is the 64-bit FNV-1a hash of the webapp bundle, computed when the plugin is loaded
	BundleHash []byte `json:"-"`
}

func (m *Manifest) HasClient() bool {
	return m.Webapp != nil
}

func (m *Manifest) ClientManifest() *Manifest {
	cm := new(Manifest)
	*cm = *m
	cm.Name = m.Name
	cm.Description = ""
	cm.Server = nil
	if cm.Webapp != nil {
		cm.Webapp = new(ManifestWebapp)
		*cm.Webapp = *m.Webapp
		cm.Webapp.BundlePath = m.clientBundlePath()
	}
	return cm
}

func (m *Manifest) clientBundlePath() string {
	return "/static/" + m.Id + "/" + fmt.Sprintf("%s_%x_bundle.js", m.Id, m.Webapp.BundleHash)
}

// PreAuthClientManifest returns the minimal manifest needed by an unauthenticated client to load
// the plugin's webapp bundle.
func (m *Manifest) PreAuthClientManifest() *Manifest {
	cm := &Manifest{
		Id:      m.Id,
		Name:    m.Name,
		Version: m.Version,
	}
	if m.Webapp != nil {
		cm.Webapp = &ManifestWebapp{
			BundlePath: m.clientBundlePath(),
			PreAuth:    m.Webapp.PreAuth,
		}
	}
	return cm
}

// GetExecutableForRuntime returns the path to the executable for the given runtime architecture.
//
// If the manifest defines multiple executables, but none match, or if only a single executable
// is defined, the Executable field will be returned. This method does not guarantee that the
// resulting binary can actually execute on the given platform.
func (m *Manifest) GetExecutableForRuntime(goOs, goArch string) string {
	server := m.Server

	if server == nil {
		return ""
	}

	var executable string
	if len(server.Executables) > 0 {
		osArch := fmt.Sprintf("%s-%s", goOs, goArch)
		executable = server.Executables[osArch]
	}

	executable = cmp.Or(executable, server.Executable)

	return executable
}

func (m *Manifest) HasServer() bool {
	return m.Server != nil
}

func (m *Manifest) HasWebapp() bool {
	return m.Webapp != nil
}

func (m *Manifest) MeetMinServerVersion(serverVersion string) (bool, error) {
	minServerVersion, err := semver.StrictNewVersion(m.MinServerVersion)
	if err != nil {
		return false, errors.New("failed to parse MinServerVersion")
	}
	sv := semver.MustParse(serverVersion)
	if sv.LessThan(minServerVersion) {
		return false, nil
	}
	return true, nil
}

func (m *Manifest) IsValid() error {
	if !IsValidPluginId(m.Id) {
		return errors.New("invalid plugin ID")
	}

	if strings.TrimSpace(m.Name) == "" {
		return errors.New("a plugin name is needed")
	}

	if m.HomepageURL != "" && !IsValidHTTPURL(m.HomepageURL) {
		return errors.New("invalid HomepageURL")
	}

	if m.SupportURL != "" && !IsValidHTTPURL(m.SupportURL) {
		return errors.New("invalid SupportURL")
	}

	if m.ReleaseNotesURL != "" && !IsValidHTTPURL(m.ReleaseNotesURL) {
		return errors.New("invalid ReleaseNotesURL")
	}

	if m.Version != "" {
		_, err := semver.StrictNewVersion(m.Version)
		if err != nil {
			return errors.Wrap(err, "failed to parse Version")
		}
	}

	if m.MinServerVersion != "" {
		_, err := semver.StrictNewVersion(m.MinServerVersion)
		if err != nil {
			return errors.Wrap(err, "failed to parse MinServerVersion")
		}
	}

	if m.SettingsSchema != nil {
		err := m.SettingsSchema.isValid()
		if err != nil {
			return errors.Wrap(err, "invalid settings schema")
		}
	}

	if m.Permissions != nil {
		switch m.Permissions.DatabaseAccess {
		case "", "all_tables":
		case "own_tables":
			return errors.New(`database_access "own_tables" is not supported yet`)
		default:
			return fmt.Errorf("invalid database_access %q", m.Permissions.DatabaseAccess)
		}
		if err := ValidateHookFailPolicies(m.Permissions.HookFailPolicies, m.Hooks); err != nil {
			return err
		}
		if err := ValidateEgressHosts(m.Permissions.EgressHosts); err != nil {
			return err
		}
	}

	return nil
}

func (s *PluginSettingsSchema) isValid() error {
	for _, setting := range s.Settings {
		err := setting.isValid()
		if err != nil {
			return err
		}
	}

	for _, section := range s.Sections {
		if err := section.IsValid(); err != nil {
			return err
		}
	}

	return nil
}

func (s *PluginSettingsSection) IsValid() error {
	if s.Key == "" {
		return errors.New("invalid empty Key")
	}

	for _, setting := range s.Settings {
		err := setting.isValid()
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *PluginSetting) isValid() error {
	pluginSettingType, err := convertTypeToPluginSettingType(s.Type)
	if err != nil {
		return err
	}

	if s.RegenerateHelpText != "" && pluginSettingType != Generated {
		return errors.New("should not set RegenerateHelpText for setting type that is not generated")
	}

	if s.Placeholder != "" && !(pluginSettingType == Generated ||
		pluginSettingType == Text ||
		pluginSettingType == LongText ||
		pluginSettingType == Number ||
		pluginSettingType == Username ||
		pluginSettingType == Custom) {
		return errors.New("should not set Placeholder for setting type not in text, generated, number, username, or custom")
	}

	if s.Options != nil {
		if pluginSettingType != Radio && pluginSettingType != Dropdown {
			return errors.New("should not set Options for setting type not in radio or dropdown")
		}

		for _, option := range s.Options {
			if option.DisplayName == "" || option.Value == "" {
				return errors.New("should not have empty Displayname or Value for any option")
			}
		}
	}

	return nil
}

func convertTypeToPluginSettingType(t string) (PluginSettingType, error) {
	var settingType PluginSettingType
	switch t {
	case "bool":
		return Bool, nil
	case "dropdown":
		return Dropdown, nil
	case "generated":
		return Generated, nil
	case "radio":
		return Radio, nil
	case "text":
		return Text, nil
	case "number":
		return Number, nil
	case "longtext":
		return LongText, nil
	case "username":
		return Username, nil
	case "custom":
		return Custom, nil
	default:
		return settingType, errors.New("invalid setting type: " + t)
	}
}

// FindManifest will find and parse the manifest in a given directory.
//
// In all cases other than a does-not-exist error, path is set to the path of the manifest file that was
// found.
//
// Manifests are JSON or YAML files named plugin.json, plugin.yaml, or plugin.yml.
func FindManifest(dir string) (manifest *Manifest, path string, err error) {
	for _, name := range []string{"plugin.yml", "plugin.yaml"} {
		path = filepath.Join(dir, name)
		f, ferr := os.Open(path)
		if ferr != nil {
			if !os.IsNotExist(ferr) {
				return nil, "", ferr
			}
			continue
		}
		b, ioerr := io.ReadAll(f)
		f.Close()
		if ioerr != nil {
			return nil, path, ioerr
		}
		var parsed Manifest
		err = yaml.Unmarshal(b, &parsed)
		if err != nil {
			return nil, path, err
		}
		manifest = &parsed
		manifest.Id = strings.ToLower(manifest.Id)
		return manifest, path, nil
	}

	path = filepath.Join(dir, "plugin.json")
	f, ferr := os.Open(path)
	if ferr != nil {
		if os.IsNotExist(ferr) {
			path = ""
		}
		return nil, path, ferr
	}
	defer f.Close()
	var parsed Manifest
	err = json.NewDecoder(f).Decode(&parsed)
	if err != nil {
		return nil, path, err
	}
	manifest = &parsed
	manifest.Id = strings.ToLower(manifest.Id)
	return manifest, path, nil
}
