#pragma once
#include <stdint.h>

// State codes matching Go audio.State mapping.
enum {
    WOX_AUDIO_STATE_STOPPED    = 0,
    WOX_AUDIO_STATE_CONNECTING = 1,
    WOX_AUDIO_STATE_PLAYING    = 2,
    WOX_AUDIO_STATE_PAUSED     = 3,
    WOX_AUDIO_STATE_ENDED      = 4,
    WOX_AUDIO_STATE_ERROR      = 5,
};

int wox_darwin_play_effect(const char *path, float volume, char *err_buf, int err_len);

void *wox_darwin_media_start(uint64_t session_id, const char *source, float volume, int loop, float crossfade_seconds, int spectrum_bands, int paused, int video, char *err_buf, int err_len);
void wox_darwin_media_pause(void *handle);
void wox_darwin_media_resume(void *handle);
void wox_darwin_media_stop(void *handle);
void wox_darwin_media_set_volume(void *handle, float volume);
double wox_darwin_media_position(void *handle);
double wox_darwin_media_duration(void *handle);

// Test helpers: error classification and adaptive live rebuffer target progression.
int wox_darwin_classify_test_error(const char *domain, int code, const char *nested_domain, int nested_code, int is_http, char *out_buf, int out_len);
double wox_darwin_live_rebuffer_target_seconds(int stall_streak);
