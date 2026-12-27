// Package extension adapts locally built Raycast commands to existing Wox plugin capabilities.
package extension

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"wox/common"
	"wox/plugin"
	"wox/plugin/thirdparty/raycast/brand"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/util"
)

const DirectoryName = "raycast"
const Runtime plugin.Runtime = "RAYCAST"

func isSafeName(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	c := s[0]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c = s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

type PreferenceType string

const (
	prefText        PreferenceType = "text"
	prefTextfield   PreferenceType = "textfield"
	prefPassword    PreferenceType = "password"
	prefCheckbox    PreferenceType = "checkbox"
	prefDropdown    PreferenceType = "dropdown"
	prefDirectory   PreferenceType = "directory"
	prefFile        PreferenceType = "file"
	prefApplication PreferenceType = "appPicker"
)

type Preference struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Type        PreferenceType `json:"type"`
	Multiple    bool           `json:"multiple"`
	Required    *bool          `json:"required"`
	Optional    *bool          `json:"optional"`
	Placeholder string         `json:"placeholder"`
	Default     any            `json:"default"`
	Data        []struct {
		Title string `json:"title"`
		Value string `json:"value"`
	} `json:"data"`
}

type CommandMode string

const (
	ModeView   CommandMode = "view"
	ModeNoView CommandMode = "no-view"
)

type Command struct {
	Name              string       `json:"name"`
	Title             string       `json:"title"`
	Description       string       `json:"description"`
	Mode              CommandMode  `json:"mode"`
	Icon              string       `json:"icon"`
	Interval          string       `json:"interval"`
	DisabledByDefault bool         `json:"disabledByDefault"`
	Preferences       []Preference `json:"preferences"`
	Arguments         []Preference `json:"arguments"`
}

// usesSearchArgument maps a single text argument onto the ordinary Wox search input.
func (c Command) usesSearchArgument() bool {
	return len(c.Arguments) == 1 && c.Arguments[0].Type == prefText
}

// An optional search term and mode can be edited in the view itself.
// Structured input, required fields and headless commands keep their argument forms.
func (c Command) hasOptionalSearchMode() bool {
	if c.Mode != ModeView || len(c.Arguments) != 2 || c.Arguments[0].Type != prefText || c.Arguments[1].Type != prefDropdown {
		return false
	}
	for _, arg := range c.Arguments {
		if arg.Required == nil || *arg.Required {
			return false
		}
	}
	return true
}

func (c Command) needsSearchInput(search string) bool {
	return c.usesSearchArgument() && (c.Arguments[0].Required == nil || *c.Arguments[0].Required) && strings.TrimSpace(search) == ""
}

type Manifest struct {
	External    []string     `json:"external"`
	Name        string       `json:"name"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Author      string       `json:"author"`
	Owner       string       `json:"owner"`
	Version     string       `json:"version"`
	Icon        string       `json:"icon"`
	Platforms   []string     `json:"platforms"`
	Commands    []Command    `json:"commands"`
	Preferences []Preference `json:"preferences"`
}

// IssueReason is a translation key suffix, never a setting value or raw parser error.
type IssueReason string

const (
	IssueDisabled   IssueReason = "disabled"
	IssueMode       IssueReason = "mode"
	IssueMissing    IssueReason = "entry"
	IssueArguments  IssueReason = "arguments"
	IssuePreference IssueReason = "preference"
)

type CommandIssue struct {
	Command string
	Reason  IssueReason
}

func (m Manifest) OwnerOrAuthor() string {
	if m.Owner != "" {
		return m.Owner
	}
	return m.Author
}

// Descriptor keeps the original manifest alongside Wox's catalog representation.
type Descriptor struct {
	Manifest Manifest
	Metadata plugin.Metadata
	Commands []Command
	Issues   []CommandIssue
}

func CollectionDirectory() string {
	return filepath.Join(util.GetLocation().GetPluginDirectory(), DirectoryName)
}

// Parse validates an installed extension directory and its built commands without executing code.
func Parse(path string) (Descriptor, error) {
	directory, err := filepath.Abs(path)
	if err != nil {
		return Descriptor{}, err
	}
	raw, err := readManifest(directory)
	if err != nil {
		return Descriptor{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Descriptor{}, err
	}
	if !isSafeName(m.Name) || !isSafeName(m.Author) || (m.Owner != "" && !isSafeName(m.Owner)) || m.Title == "" {
		return Descriptor{}, fmt.Errorf("Raycast manifest requires a safe name, author and title")
	}
	d := Descriptor{Manifest: m}
	seen := map[string]bool{}
	for _, c := range m.Commands {
		// Invalid identities and unsafe files remain fatal even when another command is usable.
		if !isSafeName(c.Name) || seen[strings.ToLower(c.Name)] {
			return Descriptor{}, fmt.Errorf("invalid or repeated Raycast command: %s", c.Name)
		}
		seen[strings.ToLower(c.Name)] = true
		reason, err := inspectCommand(directory, &c)
		if err != nil {
			return Descriptor{}, err
		}
		if reason != "" {
			d.Issues = append(d.Issues, CommandIssue{Command: c.Name, Reason: reason})
			continue
		}
		if c.Title == "" {
			c.Title = c.Name
		}
		if c.Icon == "" {
			c.Icon = m.Icon
		}
		d.Commands = append(d.Commands, c)
	}
	version := m.Version
	if version == "" {
		version = "1.0.0"
	}
	d.Metadata = plugin.Metadata{
		Id: "raycast." + strings.ToLower(m.OwnerOrAuthor()) + "." + strings.ToLower(m.Name), Name: common.I18nString(m.Title),
		Author: m.Author, Version: version, MinWoxVersion: "2.0.0", Runtime: string(Runtime),
		Description: common.I18nString(m.Description), Icon: assetIcon(directory, m.Icon).String(),
		Directory: directory, Entry: "package.json", TriggerKeywords: []string{m.Name},
		Features: []plugin.MetadataFeature{
			{Name: plugin.MetadataFeatureIgnoreAutoScore},
			{Name: plugin.MetadataFeatureDeepLink},
			{Name: plugin.MetadataFeatureQueryEnv, Params: map[string]any{"requireActiveWindowPid": true, "requireActiveWindowId": true}},
		},
	}
	for _, platform := range m.Platforms {
		switch platform {
		case "macOS":
			d.Metadata.SupportedOS = append(d.Metadata.SupportedOS, "Darwin")
		case "Windows":
			d.Metadata.SupportedOS = append(d.Metadata.SupportedOS, "Windows")
		case "Linux":
			d.Metadata.SupportedOS = append(d.Metadata.SupportedOS, "Linux")
		default:
			return Descriptor{}, fmt.Errorf("unknown Raycast platform %q", platform)
		}
	}
	defs, err := preferenceDefinitions(m.Preferences, "preference:")
	if err != nil {
		return Descriptor{}, err
	}
	d.Metadata.SettingDefinitions = defs
	d.Metadata.QueryRequirements.AnyQuery = requiredPreferences(m.Preferences, "preference:")
	d.Metadata.QueryRequirements.QueryWithCommand = make(map[string][]plugin.MetadataQueryRequirement)
	for _, command := range d.Commands {
		// A sole command consumes the entire search, including words matching its internal name.
		if len(d.Commands) > 1 {
			d.Metadata.Commands = append(d.Metadata.Commands, plugin.MetadataCommand{Command: command.Name, Description: common.I18nString(command.Title)})
		}
		prefix := "command:" + command.Name + ":"
		requirements := requiredPreferences(command.Preferences, prefix)
		if len(d.Commands) == 1 {
			d.Metadata.QueryRequirements.QueryWithoutCommand = requirements
		}
		if len(requirements) > 0 {
			d.Metadata.QueryRequirements.QueryWithCommand[command.Name] = requirements
		}
		commandDefs, err := preferenceDefinitions(command.Preferences, prefix)
		if err != nil {
			return Descriptor{}, err
		}
		d.Metadata.SettingDefinitions = append(d.Metadata.SettingDefinitions, commandDefs...)
	}
	if len(d.Commands) == 0 {
		return d, fmt.Errorf("no supported Raycast view or no-view commands")
	}
	return d, nil
}

// inspectCommand isolates unsupported command-local declarations without relaxing the installer's file policy.
func inspectCommand(directory string, c *Command) (IssueReason, error) {
	if c.DisabledByDefault {
		return IssueDisabled, nil
	}
	if c.Interval != "" || (c.Mode != ModeView && c.Mode != ModeNoView) {
		return IssueMode, nil
	}
	info, err := os.Lstat(filepath.Join(directory, c.Name+".js"))
	if os.IsNotExist(err) {
		return IssueMissing, nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("invalid Raycast entry %s", c.Name)
	}
	for i := range c.Arguments {
		// Source manifests use optional while installed manifests use required.
		if c.Arguments[i].Required == nil {
			optional := c.Arguments[i].Optional
			required := optional == nil || !*optional
			// A view can provide its own prompt when the installed manifest has no input policy.
			if c.Mode == ModeView && len(c.Arguments) == 1 && c.Arguments[i].Type == prefText && optional == nil && c.Arguments[i].Placeholder != "" {
				required = false
			}
			c.Arguments[i].Required = &required
		}
	}
	if _, err := preferenceDefinitions(c.Arguments, ""); err != nil {
		return IssueArguments, nil
	}
	if _, err := preferenceDefinitions(c.Preferences, "command:"+c.Name+":"); err != nil {
		return IssuePreference, nil
	}
	return "", nil
}

// preferenceDefinitions keeps each setting namespace unambiguous for import and launch.
func preferenceDefinitions(prefs []Preference, prefix string) (definition.PluginSettingDefinitions, error) {
	var defs definition.PluginSettingDefinitions
	seen := make(map[string]bool)
	for _, pref := range prefs {
		if seen[pref.Name] {
			return nil, fmt.Errorf("duplicate preference %q", pref.Name)
		}
		seen[pref.Name] = true
		// Some manifests only specify a default for another platform or refer
		// to a removed choice. Suggest the first option for explicit confirmation.
		if prefix != "" && pref.Type == prefDropdown && pref.Required != nil && *pref.Required && len(pref.Data) > 0 && pref.defaultText() == "" {
			pref.Default = pref.Data[0].Value
		}
		item, err := preferenceDefinition(pref, prefix+pref.Name)
		if err != nil {
			return nil, err
		}
		item.LocalOnly = pref.Type == prefPassword || pref.pathType()
		defs = append(defs, item)
	}
	return defs, nil
}

// readManifest bounds preview and discovery reads before allocating the manifest contents.
func readManifest(directory string) ([]byte, error) {
	filename := filepath.Join(directory, "package.json")
	info, err := os.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid Raycast manifest file")
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (2<<20)+1))
	if len(raw) > 2<<20 {
		return nil, fmt.Errorf("Raycast manifest is too large")
	}
	return raw, err
}

// preferenceDefinition translates the fields Wox already knows how to edit.
func preferenceDefinition(p Preference, key string) (definition.PluginSettingDefinitionItem, error) {
	if !isSafeName(p.Name) {
		return definition.PluginSettingDefinitionItem{}, fmt.Errorf("invalid preference name %q", p.Name)
	}
	label := p.Title
	if label == "" {
		label = p.Placeholder
	}
	if label == "" {
		label = p.Name
	}
	value := p.defaultText()
	var checks []validator.PluginSettingValidator
	if p.Required != nil && *p.Required {
		checks = append(checks, validator.PluginSettingValidator{Type: validator.PluginSettingValidatorTypeNotEmpty, Value: &validator.PluginSettingValidatorNotEmpty{}})
	}
	switch p.Type {
	case prefCheckbox:
		if value == "" {
			value = "false"
		}
		return definition.PluginSettingDefinitionItem{Type: definition.PluginSettingDefinitionTypeCheckBox, Value: &definition.PluginSettingValueCheckBox{Key: key, Label: label, Tooltip: p.Description, DefaultValue: value}}, nil
	case prefDropdown:
		options := []definition.PluginSettingValueSelectOption{}
		for _, option := range p.Data {
			options = append(options, definition.PluginSettingValueSelectOption{Label: option.Title, Value: option.Value})
		}
		return definition.PluginSettingDefinitionItem{Type: definition.PluginSettingDefinitionTypeSelect, Value: &definition.PluginSettingValueSelect{Key: key, Label: label, Tooltip: p.Description, DefaultValue: value, Options: options, Validators: checks}}, nil
	case prefDirectory, prefApplication, prefFile:
		column := definition.PluginSettingValueTableColumnTypeFilePath
		var extensions []string
		if p.Type == prefApplication {
			if util.IsMacOS() {
				extensions = []string{"app"}
			} else if util.IsWindows() {
				extensions = []string{"exe", "lnk"}
			}
		}
		if p.Type == prefDirectory {
			column = definition.PluginSettingValueTableColumnTypeDirPath
		}
		if p.Multiple {
			return definition.PluginSettingDefinitionItem{Type: definition.PluginSettingDefinitionTypeTable, Value: &definition.PluginSettingValueTable{Key: key, Title: label, Tooltip: p.Description, DefaultValue: value, Columns: []definition.PluginSettingValueTableColumn{{Key: "path", Label: label, Type: column, Extensions: extensions, Validators: checks}}}}, nil
		}
		if p.Type == prefDirectory {
			return definition.PluginSettingDefinitionItem{Type: definition.PluginSettingDefinitionTypeDirPath, Value: &definition.PluginSettingValueDirPath{Key: key, Label: label, Tooltip: p.Description, DefaultValue: value, Validators: checks}}, nil
		}
		return definition.PluginSettingDefinitionItem{Type: definition.PluginSettingDefinitionTypeFilePath, Value: &definition.PluginSettingValueFilePath{Key: key, Label: label, Tooltip: p.Description, Extensions: extensions, DefaultValue: value, Validators: checks}}, nil
	case prefTextfield, prefText, prefPassword:
		kind := definition.PluginSettingDefinitionTypeTextBox
		if p.Type == prefPassword {
			kind = definition.PluginSettingDefinitionTypePassword
		}
		return definition.PluginSettingDefinitionItem{Type: kind, Value: &definition.PluginSettingValueTextBox{Key: key, Label: label, Tooltip: p.Description, DefaultValue: value, Validators: checks}}, nil
	default:
		return definition.PluginSettingDefinitionItem{}, fmt.Errorf("unsupported Raycast preference type %q", p.Type)
	}
}

// assetIcon confines relative manifest assets to the copied extension directory.
func assetIcon(directory, name string) common.WoxImage {
	if name == "" || filepath.IsAbs(name) || strings.Contains(name, "..") {
		return brand.Image()
	}
	for _, candidate := range []string{filepath.Join(directory, "assets", name), filepath.Join(directory, name)} {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return common.NewWoxImageAbsolutePath(candidate)
		}
	}
	return brand.Image()
}
