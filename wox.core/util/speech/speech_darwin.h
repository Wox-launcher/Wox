#ifndef WOX_SPEECH_DARWIN_H
#define WOX_SPEECH_DARWIN_H

#include <stdint.h>

typedef struct {
    char *id;
    char *name;
    char *language;
    char *gender;
    int is_default;
} wox_speech_voice_t;

int wox_speech_list_voices(wox_speech_voice_t **out_voices, int *out_count);
void wox_speech_free_voices(wox_speech_voice_t *voices, int count);

int wox_speech_speak(uint64_t seq, const char *text, const char *language, const char *voice_id, double rate, double pitch, double volume);
int wox_speech_stop(uint64_t seq);

#endif
