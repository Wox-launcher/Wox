#ifndef CLIPBOARD_WINDOWS_H
#define CLIPBOARD_WINDOWS_H

#include <windows.h>

// Content type constants
#define CLIPBOARD_TYPE_EMPTY 0
#define CLIPBOARD_TYPE_TEXT  1
#define CLIPBOARD_TYPE_IMAGE 2
#define CLIPBOARD_TYPE_FILE  3

// Conditional write sentinel returned when the clipboard sequence changed before EmptyClipboard.
#define CLIPBOARD_ERR_CHANGED 1

// BitmapInfo is returned alongside DIB data so Go can decode the image.
typedef struct {
    int headerSize;
    int width;
    int height;
    int bitCount;
    int compression;
    int sizeImage;
    int clrUsed;
} BitmapInfo;

int clipboardGetContentType();
int clipboardReadText(wchar_t **outText, int *outLen);
int clipboardReadFilePaths(wchar_t **outPaths, int *outLen);
int clipboardReadImage(unsigned char **outData, int *outLen, int *outIsPNG, BitmapInfo *outInfo);
int clipboardReadImageSnapshot(const wchar_t *stagePath, int spillThreshold, unsigned char **outData, int *outLen, int *outIsPNG, int *outStaged, BitmapInfo *outInfo);
void clipboardReleaseDataCache();
int clipboardWriteText(const wchar_t *text, int textLen);
int clipboardWriteMarkedText(const wchar_t *text, int textLen);
int clipboardWriteTextIfSequence(const wchar_t *text, int textLen, DWORD expectedSeq);
int clipboardWriteFilePaths(const wchar_t *paths, int totalLen);
int clipboardWriteFilePathsIfSequence(const wchar_t *paths, int totalLen, DWORD expectedSeq);
int clipboardWriteImage(const unsigned char *pngData, int pngLen,
                        const unsigned char *dibData, int dibLen);
int clipboardWriteImageIfSequence(const unsigned char *pngData, int pngLen,
                                  const unsigned char *dibData, int dibLen,
                                  DWORD expectedSeq);
int clipboardWriteAnimatedGIF(const wchar_t *paths, int totalLen,
                              const unsigned char *gifData, int gifLen);
int clipboardWriteAnimatedGIFIfSequence(const wchar_t *paths, int totalLen,
                                        const unsigned char *gifData, int gifLen,
                                        DWORD expectedSeq);
DWORD clipboardGetSequenceNumber();
int clipboardIsSensitive();
int clipboardGetDiagnosticInfo(char *buf, int bufLen);

#endif
