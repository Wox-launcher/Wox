#ifndef WOX_FILE_PREVIEW_DARWIN_H
#define WOX_FILE_PREVIEW_DARWIN_H

#include "native_darwin.h"

int32_t wox_file_preview_show(WoxDarwinWindow *window, const char *path, float x, float y, float width, float height, float radius);
void wox_file_preview_hide(WoxDarwinWindow *window);
void wox_file_preview_occlude(WoxDarwinWindow *window, float x, float y, float width, float height);
int32_t wox_file_preview_scroll_page(WoxDarwinWindow *window, int32_t forward);

#endif
