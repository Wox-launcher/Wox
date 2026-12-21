#ifndef WOX_SPEECH_WINDOWS_H
#define WOX_SPEECH_WINDOWS_H

#include <stdint.h>

typedef struct {
    char *id;
    char *name;
    char *language;
    char *gender;
    int is_default;
} wox_win_speech_voice_t;

int wox_win_speech_init_thread(void);
int wox_win_speech_is_speaking(void);
int wox_win_speech_list_voices(wox_win_speech_voice_t **out_voices, int *out_count);
void wox_win_speech_free_voices(wox_win_speech_voice_t *voices, int count);

int wox_win_speech_speak(const wchar_t *text, const wchar_t *voice_id, long rate, unsigned short volume);
int wox_win_speech_stop(void);

#endif
