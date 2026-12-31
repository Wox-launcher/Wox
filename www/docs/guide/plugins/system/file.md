# File Plugin

The File plugin searches files and folders using a local index. Use the `f` keyword when you want file results instead of global app, web, or calculator results.

![The File plugin](/images/guide/plugin_file.png)

## Quick Start

```text
f report
f README.md
f Documents invoice
f .pdf
```

The first run may show indexing status while Wox scans configured roots. Results become faster and more complete after the initial index is ready. An empty `f` query lists recent files from the OS.

## Search within a folder

To open a folder search with a shortcut, go to **Settings → Hotkeys → Query Hotkey** and save `f in:"~/Documents"` or `f in:"D:\Projects"`. Use the quotes even for paths without spaces so you can type immediately after the closing quote. You can also assign a shortcut to the query text from a result's action panel.

- `f in:"~/Documents" invoice` searches names in the folder and its subfolders. Omit the name to list indexed entries. Add `file:` for files only.
- `f parent:"~/Documents" invoice` searches direct children only. The result action panel can toggle subfolders.
- A single folder applies to the entire query, including all OR branches. Use an absolute path or `~/`. Only indexed entries are available. A folder outside the index never falls back to a global search.
- Results show up to 100 name matches. Keep typing to narrow all eligible entries, including those outside the first 100.

## Search syntax

Type `f ?` for examples, or `f ? ext` to narrow the list. Press Enter to insert one. These operators apply to explicit File searches. Quote a literal such as `"ext:pdf"` to search for the text.

| Example | Meaning |
| --- | --- |
| `f report ext:pdf,docx !draft` | PDF or Word documents with “report” in the name, excluding “draft” |
| `f file: ext:go !vendor/` | Go files outside folders named vendor |
| `f folder: source` | Folders only |
| `f size:1mb..10mb dm:today` | Files from 1 to 10 MiB modified today |
| `f dm:>=2025-01-01 size:>500kb` | Files modified on or after the given local date and larger than 500 KiB |
| `f report?.pdf` | A single character after report. Use `*` for any number |
| `f ^report .pdf$` | Names starting with report and ending with .pdf |
| `f regex:^IMG_[0-9]+` | Case-insensitive Go regular expression on the name. Quote patterns containing spaces |
| `f report ext:pdf \| notes ext:txt` | Either branch may match. Surround the vertical bar with spaces |

Sizes use binary units (B, KB, MB, GB, TB). Dates accept `today`, `yesterday` and `YYYY-MM-DD`. Unknown size or modification time does not satisfy a filter on that field. For filtered content search, select **Content** and include text to find, for example `f in:"~/Documents" ext:txt invoice`. Name searches with filters do not append content hits.

## What Gets Indexed

Open **Settings -> Plugins -> File** to manage roots. The regular filename index uses those roots and skips common system/generated directories that are not useful for launcher search. On Windows, an active Fast Index service searches indexed NTFS volumes instead of limiting filename search to these roots.

Use a small, deliberate root list for best results:

- Good: home subfolders, project folders, document folders, mounted work directories.
- Avoid: whole system volumes, dependency caches, build output directories, VM images, and folders with huge generated trees.

## Fast Index (Windows)

On Windows, File Search can use optional Fast Indexing. Open **Settings -> Plugins -> File** and install the Wox NTFS service. The service reads the volume MFT and USN journal so large NTFS drives stay current without a full crawl. Installing it requires administrator access.

![Fast Indexing in File Search settings](/images/guide/plugin_filesearch.png)

Add one entry per row in **Ignore Patterns**. Use `E:\` or `E:/**` to skip an entire drive, `node_modules` to hide matching directories and their contents from filename search, or `*.tmp` to hide matching filenames. Changes apply automatically. Fast Indexing uses the configured patterns. Regular directory scans also read `.gitignore` files.

Fast Indexing is Windows-only. macOS and Linux keep using the regular root-based index. Content-search directories are configured separately from filename-search roots and remain scoped to those content directories even with Fast Index.

For a short overview of what File Search is for, see [File search launcher](/features/file-search).

## Actions

| Action | Use |
| --- | --- |
| Open | Open the file or folder with the default app |
| Enter folder / Browse folder | Press `Shift+Enter` to browse the selected folder or a file's containing folder inside Folder, using Folder's current trigger keyword |
| Open containing folder | Reveal the result in the file manager |
| Delete | Move the item to trash |
| Show context menu | Use the platform file menu when available |

While browsing, use `Shift+Enter` again to enter subfolders. `Enter` continues to open files and folders with the default app.

## Search Tips

- Use file name fragments: `f invoice q1`.
- Add an extension when you know it: `f proposal .pdf`.
- Spaces combine conditions with AND, in any order: `f amiga .txt` matches `amiga_workbench.txt`. Use double quotes for a continuous phrase: `f "release notes" .txt`.
- Add a folder hint when names are common: `f design README`.
- For the regular index, narrow the configured roots if results are too broad. Fast Index searches indexed NTFS volumes independently of filename roots; use ignore rules and more specific queries there.

## Index Status

The File plugin can show toolbar status while it prepares, scans, or syncs roots. This is normal after first launch, after root changes, or after a large file move.

If search status reports a permission problem, grant Wox access to the affected folder and let the index refresh.

## Troubleshooting

### A file is missing

1. Check the active index mode: confirm the file is under a configured root for the regular index, or on an indexed NTFS volume for Fast Index.
2. Confirm Wox has permission to read the folder.
3. Wait for indexing to finish if the file was just created.
4. Restart Wox if a removable drive or network mount was attached after Wox started.

### Search is slow

- For the regular and content indexes, remove very large generated folders from roots.
- Keep regular and content roots focused on places you actually search.
- Check logs under the Wox data directory if toolbar status stays in one phase for too long.
