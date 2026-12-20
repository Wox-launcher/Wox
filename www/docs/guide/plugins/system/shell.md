# Shell Plugin

Shell runs commands from Wox and keeps command history. Use `>` for an explicit shell query. Wox can also detect some commands globally.

![The Shell plugin](/images/guide/plugin_shell.webp)

## Quick Start

```text
> git status
> npm test
```

Type `>` followed by a space to start an interactive shell in the right pane. Press Enter on **New shell** to focus it, or keep typing in the query box to enter a one-off command. Interactive PowerShell, Bash, and Zsh create one history entry per session, titled after its first command. Completed commands and their recent output are saved to that entry. Press `Esc` to focus the query box, or `Shift+Esc` to send Escape to the shell. Leaving Shell or hiding the preview or launcher ends the session.

Use the arrow keys to select a history entry and press Enter to open it in the Shell preview. Interactive history restores the saved text in a live terminal. Scroll up to read earlier output. Commands run there extend that same history entry. Press `Esc` to return focus to the query box. For one-off commands, the Action Panel also offers **Re-execute**.

A running command shows a live indicator in history. Set a default working directory, or pick a per-command directory (home, last used, or custom) in plugin settings.

Select a command in history and open the Action Panel to run it again, stop a running command, or delete the history entry.

## Run a preset on selected files

In the Shell plugin settings, add a command with an alias such as `compress`, and turn on **Show in selection queries**. Type `{` in the script field to choose a variable. This preset uses FFmpeg to compress one video:

```text
ffmpeg -n -i {wox:selected_file} -c:v libx265 output.mp4
```

Select a video in Finder or Windows File Explorer, invoke Wox with the selection hotkey (or drag and drop the files onto Wox), and run `compress`. Set the preset’s working directory to `{wox:file_explorer_path}` to save the output in the folder you were browsing. The `-n` option preserves an existing output file.

`{wox:query}` inserts the text typed after the alias. Existing presets using `{query}` are migrated automatically. The variable menu also offers selected files, selected text, clipboard text, the browser URL, and the file manager folder. Selected files (`{wox:selected_file}`) and selected text (`{wox:selected_text}`) are populated in selection queries (via the selection hotkey or file drag-and-drop) or explicit query hotkeys, rather than normal launcher activation. Insert context variables as standalone arguments without surrounding quotes. Each selected path becomes a separate shell argument. In Python and Node.js scripts, `{wox:selected_file}` evaluates to a list or array of paths.

New presets are enabled by default. Turn on **Show in selection queries** to offer a preset when you invoke the selection hotkey. For example, a preset using `{wox:selected_file}` appears for selected files, and a preset using `{wox:selected_text}` appears for selected text.
