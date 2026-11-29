# Native file icons

Windows file-type icons use an extension-only Shell query:
`SHGetFileInfoW(extension, FILE_ATTRIBUTE_NORMAL, ..., SHGFI_ICON | SHGFI_USEFILEATTRIBUTES | sizeFlags)`.
No temporary document is created, and Wox does not parse default-app icon
locations or package resource references on this path.

`filetype_shell_windows.go` owns a lazily started COM STA worker. Requests are
serialized, cancelable while queued, and return decoded images. Every returned
HICON is released on the worker. Cancellation cannot interrupt an active Windows
call; buffered replies prevent canceled callers from blocking subsequent work.
Canceled queries do not create negative cache entries. Failed Shell requests
retain the shared generic fallback and its bounded negative-cache lifetime.
Successful icons are published through a completed temporary PNG and a
non-replacing move. Concurrent publishers reuse the first completed file, so
Windows readers never encounter partial writes or replacement sharing conflicts.

Sizes passed to fileicon are physical pixels. Shell small/large flags select
system artwork rather than guaranteeing the exact requested dimensions. The
existing rendering pipeline sizes the actual returned image. Cache version v7
invalidates artwork from the previous association-resource implementation.

Windows EXE, DLL and ICO search results retain lazy per-file extraction.
Native file-resource extraction runs within the Wox process.

References:
- [SHGetFileInfoW contract](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shgetfileinfow)
