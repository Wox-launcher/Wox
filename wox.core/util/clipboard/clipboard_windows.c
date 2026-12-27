#include "clipboard_windows.h"
#include <shlobj.h>
#include <shellapi.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>


// Registered clipboard formats (lazily initialized)
static UINT g_pngFormat = 0;
static UINT g_excludeMonitorFormat = 0;
static UINT g_canIncludeHistoryFormat = 0;

static UINT getPNGFormat() {
    if (g_pngFormat == 0) {
        g_pngFormat = RegisterClipboardFormatW(L"PNG");
    }
    return g_pngFormat;
}

static UINT getExcludeMonitorFormat() {
    if (g_excludeMonitorFormat == 0) {
        g_excludeMonitorFormat = RegisterClipboardFormatW(L"ExcludeClipboardContentFromMonitorProcessing");
    }
    return g_excludeMonitorFormat;
}

static UINT getCanIncludeHistoryFormat() {
    if (g_canIncludeHistoryFormat == 0) {
        g_canIncludeHistoryFormat = RegisterClipboardFormatW(L"CanIncludeInClipboardHistory");
    }
    return g_canIncludeHistoryFormat;
}

// openClipboardRetry opens the clipboard with up to 5 retries.
// Returns TRUE on success, FALSE on failure.
static BOOL openClipboardRetry(HWND owner) {
    for (int i = 0; i < 5; i++) {
        if (OpenClipboard(owner)) {
            return TRUE;
        }
        Sleep(10 + i * 10);
    }
    return FALSE;
}

// EmptyClipboard can fail even after OpenClipboard succeeds, so retry the
// entire write transaction before reporting a clipboard failure. When checkSeq
// is TRUE, verify the sequence number after OpenClipboard and before EmptyClipboard
// so another process's copy is never overwritten.
static int prepareClipboardWriteIfSequence(HWND *owner, BOOL checkSeq, DWORD expectedSeq) {
    // A NULL owner makes EmptyClipboard clear ownership and SetClipboardData fail.
    // Keep creation, writing, and destruction inside one C call on the same thread.
    *owner = CreateWindowExW(0, L"STATIC", L"", 0, 0, 0, 0, 0, HWND_MESSAGE, NULL, NULL, NULL);
    if (*owner == NULL) {
        return -1;
    }
    int error = -1;
    for (int i = 0; i < 5; i++) {
        if (openClipboardRetry(*owner)) {
            if (checkSeq && GetClipboardSequenceNumber() != expectedSeq) {
                CloseClipboard();
                DestroyWindow(*owner);
                return CLIPBOARD_ERR_CHANGED;
            }
            if (EmptyClipboard()) {
                return 0;
            }
            CloseClipboard();
            error = -2;
        }
        Sleep(10 + i * 10);
    }
    DestroyWindow(*owner);
    return error;
}

// closeClipboardWrite releases the temporary owner after publishing eager data.
static void closeClipboardWrite(HWND owner) {
    CloseClipboard();
    DestroyWindow(owner);
}

// copyReadableMemory avoids crashing when another application publishes an invalid clipboard handle.
static BOOL copyReadableMemory(void *destination, const void *source, SIZE_T size) {
    SIZE_T copied = 0;
    return ReadProcessMemory(GetCurrentProcess(), source, destination, size, &copied) && copied == size;
}

// clipboardReleaseDataCache drops the per-process copy user32 keeps of clipboard data fetched
// with GetClipboardData. When the data was set by another process, user32 materializes it as a
// GlobalAlloc block in this process and, because the clipboard owns that handle, only frees it
// the next time this process opens the clipboard. Wox polls the sequence number without opening
// the clipboard, so a copied screenshot would otherwise stay resident in the Wox heap until the
// clipboard content changes. An immediate open/close pair releases the copy right after a read.
void clipboardReleaseDataCache() {
    if (openClipboardRetry(NULL)) {
        CloseClipboard();
    }
}

// closeClipboardAndReleaseCache closes the clipboard and then opens it again so user32 can
// drop the materialized GetClipboardData copy. The second open must happen after CloseClipboard;
// opening while this thread still holds the clipboard does nothing.
static void closeClipboardAndReleaseCache(void) {
    CloseClipboard();
    clipboardReleaseDataCache();
}

// clipboardGetContentType checks what type of data is on the clipboard.
// Returns: 0=empty, 1=text, 2=image, 3=file
// Priority: file > image > text
int clipboardGetContentType() {
    if (IsClipboardFormatAvailable(CF_HDROP)) {
        return CLIPBOARD_TYPE_FILE;
    }

    UINT pngFmt = getPNGFormat();
    if (IsClipboardFormatAvailable(CF_DIB) ||
        IsClipboardFormatAvailable(CF_DIBV5) ||
        (pngFmt != 0 && IsClipboardFormatAvailable(pngFmt))) {
        return CLIPBOARD_TYPE_IMAGE;
    }

    if (IsClipboardFormatAvailable(CF_UNICODETEXT)) {
        return CLIPBOARD_TYPE_TEXT;
    }

    return CLIPBOARD_TYPE_EMPTY;
}

// clipboardReadText reads CF_UNICODETEXT from the clipboard.
// On success, *outText is a malloc'd UTF-16 buffer, *outLen is the number of wchar_t characters (not including null).
// Caller must free *outText. Returns 0 on success, negative on error.
int clipboardReadText(wchar_t **outText, int *outLen) {
    *outText = NULL;
    *outLen = 0;

    if (!IsClipboardFormatAvailable(CF_UNICODETEXT)) {
        return -1;  // no text data
    }

    if (!openClipboardRetry(NULL)) {
        return -2;  // failed to open
    }

    HANDLE hMem = GetClipboardData(CF_UNICODETEXT);
    if (hMem == NULL) {
        CloseClipboard();
        return -3;
    }

    SIZE_T sizeBytes = GlobalSize(hMem);
    if (sizeBytes == 0) {
        CloseClipboard();
        return -4;
    }

    wchar_t *pMem = (wchar_t *)GlobalLock(hMem);
    if (pMem == NULL) {
        CloseClipboard();
        return -5;
    }

    // Limit to 32 MB
    SIZE_T maxBytes = 32 * 1024 * 1024;
    if (sizeBytes > maxBytes) {
        sizeBytes = maxBytes;
    }

    int charCount = (int)(sizeBytes / sizeof(wchar_t));
    if (charCount <= 0) {
        GlobalUnlock(hMem);
        CloseClipboard();
        return -6;
    }

    // Find actual string length (null-terminated)
    int actualLen = 0;
    while (actualLen < charCount && pMem[actualLen] != 0) {
        actualLen++;
    }

    wchar_t *buf = (wchar_t *)malloc((actualLen + 1) * sizeof(wchar_t));
    if (buf == NULL) {
        GlobalUnlock(hMem);
        CloseClipboard();
        return -7;
    }
    memcpy(buf, pMem, actualLen * sizeof(wchar_t));
    buf[actualLen] = 0;

    GlobalUnlock(hMem);
    CloseClipboard();

    *outText = buf;
    *outLen = actualLen;
    return 0;
}

// clipboardReadFilePaths reads CF_HDROP from the clipboard.
// Returns file paths as a null-separated, double-null-terminated wide string buffer.
// *outLen is the total number of wchar_t (including separating nulls and the final double null).
// Caller must free *outPaths. Returns 0 on success, negative on error.
int clipboardReadFilePaths(wchar_t **outPaths, int *outLen) {
    *outPaths = NULL;
    *outLen = 0;

    if (!IsClipboardFormatAvailable(CF_HDROP)) {
        return -1;
    }

    if (!openClipboardRetry(NULL)) {
        return -2;
    }

    HANDLE hDrop = GetClipboardData(CF_HDROP);
    if (hDrop == NULL) {
        closeClipboardAndReleaseCache();
        return -3;
    }

    UINT fileCount = DragQueryFileW((HDROP)hDrop, 0xFFFFFFFF, NULL, 0);
    if (fileCount == 0) {
        closeClipboardAndReleaseCache();
        return -4;
    }

    // Calculate total buffer size needed
    int totalChars = 0;
    for (UINT i = 0; i < fileCount; i++) {
        UINT pathLen = DragQueryFileW((HDROP)hDrop, i, NULL, 0);
        totalChars += pathLen + 1;  // +1 for null separator
    }
    totalChars++;  // final null for double-null termination

    wchar_t *buf = (wchar_t *)malloc(totalChars * sizeof(wchar_t));
    if (buf == NULL) {
        closeClipboardAndReleaseCache();
        return -7;
    }

    int pos = 0;
    for (UINT i = 0; i < fileCount; i++) {
        UINT pathLen = DragQueryFileW((HDROP)hDrop, i, NULL, 0);
        DragQueryFileW((HDROP)hDrop, i, buf + pos, pathLen + 1);
        pos += pathLen;
        buf[pos] = 0;  // null separator
        pos++;
    }
    buf[pos] = 0;  // final null

    closeClipboardAndReleaseCache();

    *outPaths = buf;
    *outLen = totalChars;
    return 0;
}

// clipboardReadImage reads image data from the clipboard.
// Tries PNG format first, then CF_DIB.
// On success, *outData is a malloc'd buffer, *outLen is byte count, *outIsPNG indicates format.
// Caller must free *outData. Returns 0 on success, negative on error.
int clipboardReadImage(unsigned char **outData, int *outLen, int *outIsPNG, BitmapInfo *outInfo) {
    *outData = NULL;
    *outLen = 0;
    *outIsPNG = 0;
    memset(outInfo, 0, sizeof(BitmapInfo));

    UINT pngFmt = getPNGFormat();
    int hasPNG = (pngFmt != 0 && IsClipboardFormatAvailable(pngFmt));
    int hasDIB = IsClipboardFormatAvailable(CF_DIB);
    int hasDIBV5 = IsClipboardFormatAvailable(CF_DIBV5);

    if (!hasPNG && !hasDIB && !hasDIBV5) {
        return -1;  // no image data
    }

    if (!openClipboardRetry(NULL)) {
        return -2;
    }

    // Try PNG first (higher fidelity, supports transparency natively)
    if (hasPNG) {
        HANDLE hPng = GetClipboardData(pngFmt);
        if (hPng != NULL) {
            SIZE_T pngSize = GlobalSize(hPng);
            if (pngSize > 0 && pngSize <= 128 * 1024 * 1024) {
                void *pPng = GlobalLock(hPng);
                if (pPng != NULL) {
                    unsigned char *buf = (unsigned char *)malloc(pngSize);
                    if (buf != NULL) {
                        if (!copyReadableMemory(buf, pPng, pngSize)) {
                            free(buf);
                            buf = NULL;
                        }
                    }
                    if (buf != NULL) {
                        GlobalUnlock(hPng);
                        closeClipboardAndReleaseCache();

                        *outData = buf;
                        *outLen = (int)pngSize;
                        *outIsPNG = 1;
                        return 0;
                    }
                    GlobalUnlock(hPng);
                }
            }
        }
    }

    // Fallback to CF_DIB
    if (hasDIB) {
        HANDLE hDib = GetClipboardData(CF_DIB);
        if (hDib == NULL) {
            closeClipboardAndReleaseCache();
            return -3;
        }

        SIZE_T dibSize = GlobalSize(hDib);
        if (dibSize == 0 || dibSize > 128 * 1024 * 1024) {
            closeClipboardAndReleaseCache();
            return -4;
        }

        void *pDib = GlobalLock(hDib);
        if (pDib == NULL) {
            closeClipboardAndReleaseCache();
            return -5;
        }

        unsigned char *buf = (unsigned char *)malloc(dibSize);
        if (buf == NULL) {
            GlobalUnlock(hDib);
            closeClipboardAndReleaseCache();
            return -7;
        }
        if (!copyReadableMemory(buf, pDib, dibSize)) {
            free(buf);
            GlobalUnlock(hDib);
            closeClipboardAndReleaseCache();
            return -8;
        }

        GlobalUnlock(hDib);
        closeClipboardAndReleaseCache();

        // Read metadata only from the validated private copy.
        if (dibSize >= sizeof(BITMAPINFOHEADER)) {
            BITMAPINFOHEADER *hdr = (BITMAPINFOHEADER *)buf;
            outInfo->headerSize = (int)hdr->biSize;
            outInfo->width = (int)hdr->biWidth;
            outInfo->height = (int)hdr->biHeight;
            outInfo->bitCount = (int)hdr->biBitCount;
            outInfo->compression = (int)hdr->biCompression;
            outInfo->sizeImage = (int)hdr->biSizeImage;
            outInfo->clrUsed = (int)hdr->biClrUsed;
        }

        *outData = buf;
        *outLen = (int)dibSize;
        *outIsPNG = 0;
        return 0;
    }

    if (hasDIBV5) {
        HANDLE hDib = GetClipboardData(CF_DIBV5);
        if (hDib == NULL) {
            closeClipboardAndReleaseCache();
            return -3;
        }

        SIZE_T dibSize = GlobalSize(hDib);
        if (dibSize == 0 || dibSize > 128 * 1024 * 1024) {
            closeClipboardAndReleaseCache();
            return -4;
        }

        void *pDib = GlobalLock(hDib);
        if (pDib == NULL) {
            closeClipboardAndReleaseCache();
            return -5;
        }

        unsigned char *buf = (unsigned char *)malloc(dibSize);
        if (buf == NULL) {
            GlobalUnlock(hDib);
            closeClipboardAndReleaseCache();
            return -7;
        }
        if (!copyReadableMemory(buf, pDib, dibSize)) {
            free(buf);
            GlobalUnlock(hDib);
            closeClipboardAndReleaseCache();
            return -8;
        }

        GlobalUnlock(hDib);
        closeClipboardAndReleaseCache();

        if (dibSize >= sizeof(BITMAPINFOHEADER)) {
            BITMAPINFOHEADER *hdr = (BITMAPINFOHEADER *)buf;
            outInfo->headerSize = (int)hdr->biSize;
            outInfo->width = (int)hdr->biWidth;
            outInfo->height = (int)hdr->biHeight;
            outInfo->bitCount = (int)hdr->biBitCount;
            outInfo->compression = (int)hdr->biCompression;
            outInfo->sizeImage = (int)hdr->biSizeImage;
            outInfo->clrUsed = (int)hdr->biClrUsed;
        }

        *outData = buf;
        *outLen = (int)dibSize;
        *outIsPNG = 0;
        return 0;
    }

    closeClipboardAndReleaseCache();
    return -6;
}

static BOOL writeClipboardBufferToFile(const wchar_t *path, const void *src, SIZE_T size) {
    HANDLE file = CreateFileW(path, GENERIC_WRITE, 0, NULL, CREATE_ALWAYS, FILE_ATTRIBUTE_TEMPORARY, NULL);
    if (file == INVALID_HANDLE_VALUE) {
        return FALSE;
    }
    unsigned char chunk[65536];
    SIZE_T offset = 0;
    BOOL ok = TRUE;
    while (offset < size) {
        SIZE_T n = size - offset;
        if (n > sizeof(chunk)) {
            n = sizeof(chunk);
        }
        if (!copyReadableMemory(chunk, (const unsigned char *)src + offset, n)) {
            ok = FALSE;
            break;
        }
        DWORD written = 0;
        if (!WriteFile(file, chunk, (DWORD)n, &written, NULL) || written != (DWORD)n) {
            ok = FALSE;
            break;
        }
        offset += n;
    }
    CloseHandle(file);
    if (!ok) {
        DeleteFileW(path);
    }
    return ok;
}

static int readClipboardFormatSnapshot(UINT format, int isPNG, const wchar_t *stagePath, int spillThreshold, unsigned char **outData, int *outLen, int *outIsPNG, int *outStaged, BitmapInfo *outInfo) {
    HANDLE hMem = GetClipboardData(format);
    if (hMem == NULL) {
        return -3;
    }
    SIZE_T size = GlobalSize(hMem);
    if (size == 0 || size > 128 * 1024 * 1024) {
        return -4;
    }
    void *pMem = GlobalLock(hMem);
    if (pMem == NULL) {
        return -5;
    }

    if (!isPNG && size >= sizeof(BITMAPINFOHEADER)) {
        BITMAPINFOHEADER hdr;
        if (!copyReadableMemory(&hdr, pMem, sizeof(BITMAPINFOHEADER))) {
            GlobalUnlock(hMem);
            return -8;
        }
        outInfo->headerSize = (int)hdr.biSize;
        outInfo->width = (int)hdr.biWidth;
        outInfo->height = (int)hdr.biHeight;
        outInfo->bitCount = (int)hdr.biBitCount;
        outInfo->compression = (int)hdr.biCompression;
        outInfo->sizeImage = (int)hdr.biSizeImage;
        outInfo->clrUsed = (int)hdr.biClrUsed;
    }

    if (stagePath != NULL && size >= (SIZE_T)spillThreshold) {
        BOOL stagedOK = writeClipboardBufferToFile(stagePath, pMem, size);
        GlobalUnlock(hMem);
        if (!stagedOK) {
            return -8;
        }
        *outStaged = 1;
        *outLen = (int)size;
        *outIsPNG = isPNG;
        return 0;
    }

    unsigned char *buf = (unsigned char *)malloc(size);
    if (buf == NULL) {
        GlobalUnlock(hMem);
        return -7;
    }
    if (!copyReadableMemory(buf, pMem, size)) {
        free(buf);
        GlobalUnlock(hMem);
        return -8;
    }
    GlobalUnlock(hMem);
    *outData = buf;
    *outLen = (int)size;
    *outIsPNG = isPNG;
    return 0;
}

// clipboardReadImageSnapshot spills large PNG/DIB clipboard images directly to stagePath without a Go heap copy.
int clipboardReadImageSnapshot(const wchar_t *stagePath, int spillThreshold, unsigned char **outData, int *outLen, int *outIsPNG, int *outStaged, BitmapInfo *outInfo) {
    *outData = NULL;
    *outLen = 0;
    *outIsPNG = 0;
    *outStaged = 0;
    memset(outInfo, 0, sizeof(BitmapInfo));

    UINT pngFmt = getPNGFormat();
    int hasPNG = (pngFmt != 0 && IsClipboardFormatAvailable(pngFmt));
    int hasDIB = IsClipboardFormatAvailable(CF_DIB);
    int hasDIBV5 = IsClipboardFormatAvailable(CF_DIBV5);

    if (!hasPNG && !hasDIB && !hasDIBV5) {
        return -1;
    }
    if (!openClipboardRetry(NULL)) {
        return -2;
    }

    int rc = -6;
    if (hasPNG) {
        rc = readClipboardFormatSnapshot(pngFmt, 1, stagePath, spillThreshold, outData, outLen, outIsPNG, outStaged, outInfo);
        if (rc == 0) {
            closeClipboardAndReleaseCache();
            return 0;
        }
    }
    if (hasDIB) {
        rc = readClipboardFormatSnapshot(CF_DIB, 0, stagePath, spillThreshold, outData, outLen, outIsPNG, outStaged, outInfo);
        closeClipboardAndReleaseCache();
        return rc;
    }
    if (hasDIBV5) {
        rc = readClipboardFormatSnapshot(CF_DIBV5, 0, stagePath, spillThreshold, outData, outLen, outIsPNG, outStaged, outInfo);
        closeClipboardAndReleaseCache();
        return rc;
    }

    closeClipboardAndReleaseCache();
    return rc;
}

static int clipboardWriteTextInternal(const wchar_t *text, int textLen, BOOL checkSeq, DWORD expectedSeq, BOOL marked) {
    HWND owner;
    int prepareResult = prepareClipboardWriteIfSequence(&owner, checkSeq, expectedSeq);
    if (prepareResult != 0) {
        return prepareResult;
    }

    if (textLen <= 0) {
        // Empty text: just clear clipboard
        closeClipboardWrite(owner);
        return 0;
    }

    SIZE_T bufSize = (textLen + 1) * sizeof(wchar_t);
    HGLOBAL hMem = GlobalAlloc(GMEM_MOVEABLE, bufSize);
    if (hMem == NULL) {
        closeClipboardWrite(owner);
        return -3;
    }

    wchar_t *pMem = (wchar_t *)GlobalLock(hMem);
    if (pMem == NULL) {
        GlobalFree(hMem);
        closeClipboardWrite(owner);
        return -4;
    }
    memcpy(pMem, text, textLen * sizeof(wchar_t));
    pMem[textLen] = 0;
    GlobalUnlock(hMem);

    // Register the exclusion before publishing text. Failure must never leave plaintext behind.
    if (marked) {
        UINT format = getExcludeMonitorFormat();
        HGLOBAL marker = GlobalAlloc(GMEM_MOVEABLE | GMEM_ZEROINIT, sizeof(DWORD));
        if (!format || !marker || !SetClipboardData(format, marker)) {
            if (marker) GlobalFree(marker);
            GlobalFree(hMem);
            closeClipboardWrite(owner);
            return -6;
        }
    }

    if (SetClipboardData(CF_UNICODETEXT, hMem) == NULL) {
        GlobalFree(hMem);
        closeClipboardWrite(owner);
        return -5;
    }

    closeClipboardWrite(owner);
    return 0;
}

// clipboardWriteText writes CF_UNICODETEXT to the clipboard.
// text must be a null-terminated wide string, textLen is the number of characters (not including null).
// Returns 0 on success, negative on error.
int clipboardWriteText(const wchar_t *text, int textLen) {
    return clipboardWriteTextInternal(text, textLen, FALSE, 0, FALSE);
}

int clipboardWriteMarkedText(const wchar_t *text, int textLen) {
    return clipboardWriteTextInternal(text, textLen, FALSE, 0, TRUE);
}

// clipboardWriteTextIfSequence writes CF_UNICODETEXT only if the clipboard sequence
// still matches expectedSeq after OpenClipboard succeeds.
int clipboardWriteTextIfSequence(const wchar_t *text, int textLen, DWORD expectedSeq) {
    return clipboardWriteTextInternal(text, textLen, TRUE, expectedSeq, FALSE);
}

static int clipboardWriteFilePathsInternal(const wchar_t *paths, int totalLen, BOOL checkSeq, DWORD expectedSeq) {
    if (paths == NULL || totalLen <= 1) {
        return -1;
    }

    HWND owner;
    int prepareResult = prepareClipboardWriteIfSequence(&owner, checkSeq, expectedSeq);
    if (prepareResult == CLIPBOARD_ERR_CHANGED) {
        return CLIPBOARD_ERR_CHANGED;
    }
    if (prepareResult != 0) {
        return prepareResult == -1 ? -2 : -3;
    }

    SIZE_T dataSize = sizeof(DROPFILES) + ((SIZE_T)totalLen * sizeof(wchar_t));
    HGLOBAL hDrop = GlobalAlloc(GMEM_MOVEABLE | GMEM_ZEROINIT, dataSize);
    if (hDrop == NULL) {
        closeClipboardWrite(owner);
        return -4;
    }

    DROPFILES *dropFiles = (DROPFILES *)GlobalLock(hDrop);
    if (dropFiles == NULL) {
        GlobalFree(hDrop);
        closeClipboardWrite(owner);
        return -5;
    }

    dropFiles->pFiles = sizeof(DROPFILES);
    dropFiles->pt.x = 0;
    dropFiles->pt.y = 0;
    dropFiles->fNC = FALSE;
    dropFiles->fWide = TRUE;
    memcpy(((BYTE *)dropFiles) + sizeof(DROPFILES), paths, ((SIZE_T)totalLen * sizeof(wchar_t)));
    GlobalUnlock(hDrop);

    if (SetClipboardData(CF_HDROP, hDrop) == NULL) {
        GlobalFree(hDrop);
        closeClipboardWrite(owner);
        return -6;
    }

    closeClipboardWrite(owner);
    return 0;
}

// clipboardWriteFilePaths writes a CF_HDROP payload with a null-separated,
// double-null-terminated UTF-16 path buffer.
// Returns 0 on success, negative on error.
int clipboardWriteFilePaths(const wchar_t *paths, int totalLen) {
    return clipboardWriteFilePathsInternal(paths, totalLen, FALSE, 0);
}

// clipboardWriteFilePathsIfSequence writes CF_HDROP only if the clipboard sequence
// still matches expectedSeq after OpenClipboard succeeds.
int clipboardWriteFilePathsIfSequence(const wchar_t *paths, int totalLen, DWORD expectedSeq) {
    return clipboardWriteFilePathsInternal(paths, totalLen, TRUE, expectedSeq);
}

static int clipboardWriteAnimatedGIFInternal(const wchar_t *paths, int totalLen,
                                             const unsigned char *gifData, int gifLen,
                                             BOOL checkSeq, DWORD expectedSeq) {
    if (paths == NULL || totalLen <= 1) {
        return -1;
    }

    HWND owner;
    int prepareResult = prepareClipboardWriteIfSequence(&owner, checkSeq, expectedSeq);
    if (prepareResult == CLIPBOARD_ERR_CHANGED) {
        return CLIPBOARD_ERR_CHANGED;
    }
    if (prepareResult != 0) {
        return prepareResult == -1 ? -2 : -3;
    }

    SIZE_T dataSize = sizeof(DROPFILES) + ((SIZE_T)totalLen * sizeof(wchar_t));
    HGLOBAL hDrop = GlobalAlloc(GMEM_MOVEABLE | GMEM_ZEROINIT, dataSize);
    if (hDrop == NULL) {
        closeClipboardWrite(owner);
        return -4;
    }

    DROPFILES *dropFiles = (DROPFILES *)GlobalLock(hDrop);
    if (dropFiles == NULL) {
        GlobalFree(hDrop);
        closeClipboardWrite(owner);
        return -5;
    }

    dropFiles->pFiles = sizeof(DROPFILES);
    dropFiles->pt.x = 0;
    dropFiles->pt.y = 0;
    dropFiles->fNC = FALSE;
    dropFiles->fWide = TRUE;
    memcpy(((BYTE *)dropFiles) + sizeof(DROPFILES), paths, ((SIZE_T)totalLen * sizeof(wchar_t)));
    GlobalUnlock(hDrop);

    if (SetClipboardData(CF_HDROP, hDrop) == NULL) {
        GlobalFree(hDrop);
        closeClipboardWrite(owner);
        return -6;
    }

    if (gifData != NULL && gifLen > 0) {
        UINT gifFmt = RegisterClipboardFormatW(L"GIF");
        if (gifFmt != 0) {
            HGLOBAL hGif = GlobalAlloc(GMEM_MOVEABLE, gifLen);
            if (hGif != NULL) {
                void *pGif = GlobalLock(hGif);
                if (pGif != NULL) {
                    memcpy(pGif, gifData, gifLen);
                    GlobalUnlock(hGif);
                    if (SetClipboardData(gifFmt, hGif) == NULL) {
                        GlobalFree(hGif);
                    }
                } else {
                    GlobalFree(hGif);
                }
            }
        }
    }

    closeClipboardWrite(owner);
    return 0;
}

// clipboardWriteAnimatedGIF writes CF_HDROP and registered GIF bytes in one clipboard
// transaction so animated GIFs stay intact for apps that read either format.
int clipboardWriteAnimatedGIF(const wchar_t *paths, int totalLen,
                              const unsigned char *gifData, int gifLen) {
    return clipboardWriteAnimatedGIFInternal(paths, totalLen, gifData, gifLen, FALSE, 0);
}

// clipboardWriteAnimatedGIFIfSequence writes an animated GIF only if the clipboard
// sequence still matches expectedSeq after OpenClipboard succeeds.
int clipboardWriteAnimatedGIFIfSequence(const wchar_t *paths, int totalLen,
                                        const unsigned char *gifData, int gifLen,
                                        DWORD expectedSeq) {
    return clipboardWriteAnimatedGIFInternal(paths, totalLen, gifData, gifLen, TRUE, expectedSeq);
}

static int clipboardWriteImageInternal(const unsigned char *pngData, int pngLen,
                                       const unsigned char *dibData, int dibLen,
                                       BOOL checkSeq, DWORD expectedSeq) {
    if (dibLen <= 0) {
        return -1;  // DIB data is required
    }

    HWND owner;
    int prepareResult = prepareClipboardWriteIfSequence(&owner, checkSeq, expectedSeq);
    if (prepareResult == CLIPBOARD_ERR_CHANGED) {
        return CLIPBOARD_ERR_CHANGED;
    }
    if (prepareResult != 0) {
        return prepareResult == -1 ? -2 : -3;
    }

    // Write PNG format first (for apps that support transparency)
    UINT pngFmt = getPNGFormat();
    if (pngFmt != 0 && pngLen > 0) {
        HGLOBAL hPng = GlobalAlloc(GMEM_MOVEABLE, pngLen);
        if (hPng != NULL) {
            void *pPng = GlobalLock(hPng);
            if (pPng != NULL) {
                memcpy(pPng, pngData, pngLen);
                GlobalUnlock(hPng);
                if (SetClipboardData(pngFmt, hPng) == NULL) {
                    GlobalFree(hPng);
                    // non-fatal: continue with DIB
                }
            } else {
                GlobalFree(hPng);
            }
        }
    }

    // Write CF_DIB for compatibility
    HGLOBAL hDib = GlobalAlloc(GMEM_MOVEABLE, dibLen);
    if (hDib == NULL) {
        closeClipboardWrite(owner);
        return -4;
    }

    void *pDib = GlobalLock(hDib);
    if (pDib == NULL) {
        GlobalFree(hDib);
        closeClipboardWrite(owner);
        return -5;
    }
    memcpy(pDib, dibData, dibLen);
    GlobalUnlock(hDib);

    if (SetClipboardData(CF_DIB, hDib) == NULL) {
        GlobalFree(hDib);
        closeClipboardWrite(owner);
        return -6;
    }

    closeClipboardWrite(owner);
    return 0;
}

// clipboardWriteImage writes image data to the clipboard in both PNG (registered format) and CF_DIB formats.
// Returns 0 on success, negative on error.
int clipboardWriteImage(const unsigned char *pngData, int pngLen,
                        const unsigned char *dibData, int dibLen) {
    return clipboardWriteImageInternal(pngData, pngLen, dibData, dibLen, FALSE, 0);
}

// clipboardWriteImageIfSequence writes PNG and CF_DIB only if the clipboard sequence
// still matches expectedSeq after OpenClipboard succeeds.
int clipboardWriteImageIfSequence(const unsigned char *pngData, int pngLen,
                                  const unsigned char *dibData, int dibLen,
                                  DWORD expectedSeq) {
    return clipboardWriteImageInternal(pngData, pngLen, dibData, dibLen, TRUE, expectedSeq);
}

// clipboardGetSequenceNumber returns the current clipboard sequence number.
DWORD clipboardGetSequenceNumber() {
    return GetClipboardSequenceNumber();
}

// clipboardIsSensitive reports whether the clipboard carries Windows privacy
// markers that ask monitors and history managers to skip recording it.
int clipboardIsSensitive() {
    UINT excludeFmt = getExcludeMonitorFormat();
    if (excludeFmt != 0 && IsClipboardFormatAvailable(excludeFmt)) {
        return 1;
    }

    UINT canIncludeFmt = getCanIncludeHistoryFormat();
    if (canIncludeFmt == 0 || !IsClipboardFormatAvailable(canIncludeFmt)) {
        return 0;
    }

    // CanIncludeInClipboardHistory stores a DWORD boolean: 0 excludes from
    // history while non-zero (commonly 1 from UWP/Edge/Terminal) allows it.
    if (!openClipboardRetry(NULL)) {
        return 1;
    }

    int sensitive = 1;
    HANDLE hMem = GetClipboardData(canIncludeFmt);
    if (hMem != NULL) {
        SIZE_T size = GlobalSize(hMem);
        if (size > 0) {
            void *pMem = GlobalLock(hMem);
            if (pMem != NULL) {
                DWORD value = 0;
                SIZE_T readSize = size < sizeof(DWORD) ? size : sizeof(DWORD);
                if (copyReadableMemory(&value, pMem, readSize) && value != 0) {
                    sensitive = 0;
                }
                GlobalUnlock(hMem);
            }
        }
    }

    closeClipboardAndReleaseCache();
    return sensitive;
}

// clipboardGetDiagnosticInfo builds a diagnostic string with format availability and owner info.
// Writes to buf (max bufLen). Returns the number of characters written (excluding null).
int clipboardGetDiagnosticInfo(char *buf, int bufLen) {
    if (bufLen <= 0) return 0;

    UINT pngFmt = getPNGFormat();
    int hasPNG = (pngFmt != 0 && IsClipboardFormatAvailable(pngFmt));

    // Get clipboard owner info
    HWND hOwner = GetClipboardOwner();
    DWORD ownerPid = 0;
    if (hOwner != NULL) {
        GetWindowThreadProcessId(hOwner, &ownerPid);
    }

    // Get open clipboard window info
    HWND hOpen = GetOpenClipboardWindow();
    DWORD openPid = 0;
    if (hOpen != NULL) {
        GetWindowThreadProcessId(hOpen, &openPid);
    }

    int n = _snprintf_s(buf, bufLen, _TRUNCATE,
        "snapshot{seq=%u formats{text=%d dib=%d dibv5=%d hdrop=%d bitmap=%d png=%d png_id=%u} "
        "data_owner{hwnd=0x%p pid=%u} "
        "open_owner{hwnd=0x%p pid=%u}}",
        GetClipboardSequenceNumber(),
        IsClipboardFormatAvailable(CF_UNICODETEXT) ? 1 : 0,
        IsClipboardFormatAvailable(CF_DIB) ? 1 : 0,
        IsClipboardFormatAvailable(CF_DIBV5) ? 1 : 0,
        IsClipboardFormatAvailable(CF_HDROP) ? 1 : 0,
        IsClipboardFormatAvailable(CF_BITMAP) ? 1 : 0,
        hasPNG ? 1 : 0,
        pngFmt,
        (void *)hOwner, ownerPid,
        (void *)hOpen, openPid);

    return (n >= 0) ? n : 0;
}
