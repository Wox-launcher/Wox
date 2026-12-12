# Preview

Many results can open a preview instead of jumping straight into another app. Use this when you want to confirm a file, clipboard item, screenshot, or web page first.

## From the Result List

Many highlighted results show a preview automatically beside the list, or fill the available space for some result types. Folder browsing starts with the preview collapsed; its preview can be expanded when needed.

![Clipboard history with an automatic preview](/images/guide/plugin_clipboard.png)

Typical preview sources:

| Result | What you see |
| --- | --- |
| File | Text, images, PDF, Office documents, audio and video |
| Clipboard item | Text, image, or OCR text from a copied picture |
| Screenshot | Copy or pin the image, or save it to a note with the [Notes plugin](/features/notes) enabled |
| WebView | An embedded site panel |
| Media | Artwork, progress, and playback controls |

Text previews show the beginning of a file, up to 16 KiB or 200 lines, whichever comes first. PDF and Office documents over 5 MiB require manual loading. Wox cannot preview these documents if they exceed 50 MiB.

## Local files

The local preview controls and requirements below apply to development builds. Wox v2.5.1 and v2.5.2-beta.2 still use WebView for PDFs, audio, and video.

PDF, audio and video previews run locally without a web server or an embedded browser. Local Markdown previews show local images and skip remote images. Select a PDF and use the arrows to turn pages. Zoom with the mouse wheel and drag the page to pan. Audio and video start paused. Use the play button or `Ctrl+L` (`⌘L` on macOS) to play or pause, and drag the timeline to seek.

Use `Ctrl+Alt+←` or `Ctrl+Alt+→` (`⌘⌥←` or `⌘⌥→` on macOS) to turn a page or skip five seconds. Selecting a different file or hiding Wox stops playback.

Media support depends on system codecs. Linux uses the Poppler utilities (`pdfinfo` and `pdftoppm`) for PDF files and GStreamer for media. Windows uses the system PDF renderer and Media Foundation. If the preview is unavailable, choose **Open** to use your default application.

## Space Quick Look on Windows

On Windows, the Selection plugin can preview a file that is already selected in File Explorer or an open/save dialog.

![Space Quick Look on Windows](/images/guide/plugin_selection_quicklook.jpg)

1. Open **Settings → Plugins → Installed Plugins → Selection**.
2. Check **Enable Space Quick Look**.
3. Select one file in Explorer or a dialog.
4. Press `Space`.

Wox opens a preview-only panel for that file. This feature is available only on Windows.

## Preview Query Hotkeys

If you often preview the same thing, bind a Query Hotkey with the **Preview Query** preset. That hides the query box and toolbar so the panel is mostly the preview. See [Hotkeys](./hotkeys.md) and the [WebView example](/blog/did-you-know-wox-query-hotkey-webview).
