package extension

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"wox/common"
	"wox/plugin"
	"wox/util"
)

type launchType string

const (
	launchUser       launchType = "userInitiated"
	launchBackground launchType = "background"
)

type launchOptions struct {
	OwnerOrAuthorName, ExtensionName, Name, FallbackText string
	Type                                                 launchType
	Arguments                                            map[string]string
	Context                                              map[string]any
}

// parseCommandLink only handles exact extension routes. Other schemes retain their original handler.
func parseCommandLink(raw string) (launchOptions, bool, error) {
	var opts launchOptions
	if !strings.HasPrefix(raw, "raycast://extensions/") {
		return opts, false, nil
	}
	invalid := fmt.Errorf("invalid Raycast command link")
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || u.RawPath != "" || len(raw) > 64<<10 {
		return opts, true, invalid
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(parts) != 3 || !isSafeName(parts[0]) || !isSafeName(parts[1]) || !isSafeName(parts[2]) {
		return opts, true, invalid
	}
	opts.OwnerOrAuthorName, opts.ExtensionName, opts.Name = parts[0], parts[1], parts[2]
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return opts, true, invalid
	}
	for key, vals := range params {
		if len(vals) != 1 {
			return opts, true, invalid
		}
		switch key {
		case "arguments":
			if json.Unmarshal([]byte(vals[0]), &opts.Arguments) != nil || opts.Arguments == nil {
				return opts, true, invalid
			}
		case "context":
			if json.Unmarshal([]byte(vals[0]), &opts.Context) != nil || opts.Context == nil {
				return opts, true, invalid
			}
		case "launchType":
			opts.Type = launchType(vals[0])
		case "fallbackText":
			opts.FallbackText = vals[0]
		default:
			return opts, true, invalid
		}
	}
	if opts.Type != "" && opts.Type != launchUser && opts.Type != launchBackground {
		return opts, true, invalid
	}
	return opts, true, nil
}

// resolveCommand requires both identity components for cross-extension launches.
func (p *extensionPlugin) resolveCommand(opts launchOptions) (*extensionPlugin, Command, error) {
	target := p
	if opts.ExtensionName != "" || opts.OwnerOrAuthorName != "" {
		if !isSafeName(opts.ExtensionName) || !isSafeName(opts.OwnerOrAuthorName) {
			return nil, Command{}, fmt.Errorf("missing extension owner or name")
		}
		id := "raycast." + strings.ToLower(opts.OwnerOrAuthorName+"."+opts.ExtensionName)
		if id != p.descriptor.Metadata.Id {
			instance := plugin.GetPluginManager().GetPluginInstanceById(id)
			if instance == nil || instance.Setting == nil || instance.Setting.Disabled.Get() {
				return nil, Command{}, fmt.Errorf("extension unavailable")
			}
			target, _ = instance.Implementation().(*extensionPlugin)
			if target == nil || target.descriptor.Metadata.Id != id {
				return nil, Command{}, fmt.Errorf("extension unavailable")
			}
		}
	}
	for _, cmd := range target.descriptor.Commands {
		if cmd.Name == opts.Name {
			return target, cmd, nil
		}
	}
	return nil, Command{}, fmt.Errorf("unknown Raycast command")
}

// prepareLaunch validates the whole request before scheduling a transfer. Keep context and arguments
// out of the visible query text, including single-text arguments supplied by the caller.
func (s *commandSession) prepareLaunch(ctx context.Context, q plugin.Query, opts launchOptions, link bool) (func(), error) {
	target, cmd, err := s.owner.resolveCommand(opts)
	if err != nil {
		return nil, err
	}
	if opts.Type == "" {
		opts.Type = launchUser
	}
	if opts.Type != launchUser && opts.Type != launchBackground || opts.Type == launchBackground && cmd.Mode != ModeNoView {
		return nil, fmt.Errorf("unsupported command launch type")
	}
	if q.ContextData["raycast.launchType"] == string(launchBackground) && opts.Type != launchBackground {
		return nil, fmt.Errorf("background commands cannot open a page")
	}
	chain := strings.Fields(q.ContextData["raycast.chain"])
	chain = append(chain, s.owner.descriptor.Metadata.Id+"/"+s.command.Name)
	if len(chain) > 8 || slices.Contains(chain, target.descriptor.Metadata.Id+"/"+cmd.Name) {
		return nil, fmt.Errorf("recursive Raycast command launch")
	}
	for key := range opts.Arguments {
		if !slices.ContainsFunc(cmd.Arguments, func(arg Preference) bool { return arg.Name == key }) {
			return nil, fmt.Errorf("unknown command argument")
		}
	}
	for _, arg := range cmd.Arguments {
		if (arg.Required == nil || *arg.Required) && opts.Arguments[arg.Name] == "" {
			return nil, fmt.Errorf("missing command argument")
		}
	}
	if link {
		prompt, _ := json.Marshal(map[string]string{"title": target.descriptor.Manifest.Title, "message": cmd.Title})
		accepted, err := s.owner.confirmAlert(ctx, s, prompt)
		if err != nil {
			return nil, err
		}
		if !accepted {
			return nil, fmt.Errorf("command canceled")
		}
	}
	if opts.Arguments == nil {
		opts.Arguments = map[string]string{}
	}
	args, _ := json.Marshal(opts.Arguments)
	data, _ := json.Marshal(opts.Context)
	q.ContextData = common.ContextData{"raycast.arguments": string(args), "raycast.context": string(data), "raycast.fallback": opts.FallbackText,
		"raycast.launchType": string(opts.Type), "raycast.chain": strings.Join(chain, " "), "raycast.activation": util.GetContextTraceId(util.NewTraceContext())}
	q.Command, q.Search = cmd.Name, ""
	if target != s.owner {
		q.TriggerKeyword = ""
	}
	return func() {
		target.mu.Lock()
		closed := target.closed
		target.mu.Unlock()
		if closed {
			return
		}
		if cmd.Mode == ModeNoView {
			go target.runNoView(ctx, q, cmd, opts.Arguments)
		} else {
			target.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: target.commandQuery(q, cmd.Name), ContextData: q.ContextData})
		}
	}, nil
}

// commandTransfer intercepts mapped extension URLs only. Uninstalled links belong to the OS.
func (s *commandSession) commandTransfer(ctx context.Context, q plugin.Query, message runtimeMessage) (func(), bool, error) {
	var opts launchOptions
	link := message.Method == "open"
	if link {
		var open struct {
			Target      string
			Application *Application
		}
		if json.Unmarshal(message.Params, &open) != nil || open.Application != nil {
			return nil, false, nil
		}
		parsed, matched, err := parseCommandLink(open.Target)
		if !matched || err != nil {
			return nil, matched, err
		}
		if _, _, err := s.owner.resolveCommand(parsed); err != nil {
			return nil, false, nil
		}
		opts = parsed
	} else if len(message.Params) > 64<<10 || json.Unmarshal(message.Params, &opts) != nil {
		return nil, true, fmt.Errorf("invalid launch options")
	}
	run, err := s.prepareLaunch(ctx, q, opts, link)
	return run, true, err
}

// stageDeepLink exposes an installed command through Wox's existing plugin protocol.
// An external URL cannot execute a headless action or supply credentials without a user gesture.
func (p *extensionPlugin) stageDeepLink(ctx context.Context, args map[string]string) {
	cmd := args["command"]
	if len(args) != 1 || !isSafeName(cmd) {
		return
	}
	if _, _, err := p.resolveCommand(launchOptions{Name: cmd}); err != nil {
		return
	}
	p.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: p.commandQuery(plugin.Query{}, cmd)})
}
