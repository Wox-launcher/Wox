#pragma once
#include <stdint.h>

enum {
    WOX_WIN_AUDIO_STOPPED    = 0,
    WOX_WIN_AUDIO_CONNECTING = 1,
    WOX_WIN_AUDIO_PLAYING    = 2,
    WOX_WIN_AUDIO_PAUSED     = 3,
    WOX_WIN_AUDIO_ENDED      = 4,
    WOX_WIN_AUDIO_ERROR      = 5,
};

void *wox_win_media_start(uint64_t session_id, const char *source, float volume, int loop, int spectrum_bands, int paused, int video, char *err_buf, int err_len);
void wox_win_media_pause(void *handle);
void wox_win_media_resume(void *handle);
void wox_win_media_stop(void *handle);
void wox_win_media_set_volume(void *handle, float volume);
double wox_win_media_position(void *handle);
double wox_win_media_duration(void *handle);
