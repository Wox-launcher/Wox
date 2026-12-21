//go:build windows

#define COBJMACROS
#include <windows.h>
#include <objbase.h>
#include <sapi.h>
#include <stdlib.h>
#include <string.h>
#include "speech_windows.h"

static char *dup_wstr_utf8(const wchar_t *w) {
    if (!w) {
        return _strdup("");
    }
    int len = WideCharToMultiByte(CP_UTF8, 0, w, -1, NULL, 0, NULL, NULL);
    if (len <= 0) {
        return _strdup("");
    }
    char *buf = (char *)malloc((size_t)len);
    if (!buf) {
        return _strdup("");
    }
    WideCharToMultiByte(CP_UTF8, 0, w, -1, buf, len, NULL, NULL);
    return buf;
}

static ISpVoice *g_voice = NULL;

static int ensure_voice(void) {
    if (g_voice) {
        return 0;
    }
    HRESULT hr = CoCreateInstance(&CLSID_SpVoice, NULL, CLSCTX_ALL, &IID_ISpVoice, (void **)&g_voice);
    return SUCCEEDED(hr) ? 0 : -1;
}

int wox_win_speech_init_thread(void) {
    HRESULT hr = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
    if (FAILED(hr) && hr != RPC_E_CHANGED_MODE) {
        return -1;
    }
    return ensure_voice();
}

int wox_win_speech_is_speaking(void) {
    if (!g_voice) {
        return 0;
    }
    SPVOICESTATUS status;
    memset(&status, 0, sizeof(status));
    HRESULT hr = ISpVoice_GetStatus(g_voice, &status, NULL);
    if (FAILED(hr)) {
        return 0;
    }
    return status.dwRunningState == SPRS_IS_SPEAKING ? 1 : 0;
}

int wox_win_speech_list_voices(wox_win_speech_voice_t **out_voices, int *out_count) {
    HRESULT hrInit = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
    BOOL needUninit = SUCCEEDED(hrInit);

    ISpObjectTokenCategory *cat = NULL;
    IEnumSpObjectTokens *enumTokens = NULL;
    HRESULT hr = CoCreateInstance(&CLSID_SpObjectTokenCategory, NULL, CLSCTX_ALL, &IID_ISpObjectTokenCategory, (void **)&cat);
    if (FAILED(hr) || !cat) {
        if (needUninit) CoUninitialize();
        return -1;
    }
    hr = ISpObjectTokenCategory_SetId(cat, SPCAT_VOICES, FALSE);
    if (SUCCEEDED(hr)) {
        hr = ISpObjectTokenCategory_EnumTokens(cat, NULL, NULL, &enumTokens);
    }
    if (FAILED(hr) || !enumTokens) {
        ISpObjectTokenCategory_Release(cat);
        if (needUninit) CoUninitialize();
        return -1;
    }

    ULONG count = 0;
    IEnumSpObjectTokens_GetCount(enumTokens, &count);
    wox_win_speech_voice_t *list = count > 0 ? (wox_win_speech_voice_t *)calloc(count, sizeof(wox_win_speech_voice_t)) : NULL;
    ULONG written = 0;
    for (ULONG i = 0; i < count && list != NULL; i++) {
        ISpObjectToken *token = NULL;
        if (FAILED(IEnumSpObjectTokens_Next(enumTokens, 1, &token, NULL)) || !token) {
            continue;
        }
        wchar_t *id = NULL;
        if (SUCCEEDED(ISpObjectToken_GetId(token, &id)) && id) {
            list[written].id = dup_wstr_utf8(id);
            CoTaskMemFree(id);
        } else {
            list[written].id = _strdup("");
        }
        ISpDataKey *attrs = NULL;
        if (SUCCEEDED(ISpObjectToken_OpenKey(token, L"Attributes", &attrs)) && attrs) {
            wchar_t *name = NULL;
            wchar_t *gender = NULL;
            if (SUCCEEDED(ISpDataKey_GetStringValue(attrs, L"Name", &name)) && name) {
                list[written].name = dup_wstr_utf8(name);
                CoTaskMemFree(name);
            } else {
                list[written].name = _strdup("");
            }
            if (SUCCEEDED(ISpDataKey_GetStringValue(attrs, L"Gender", &gender)) && gender) {
                list[written].gender = dup_wstr_utf8(gender);
                CoTaskMemFree(gender);
            } else {
                list[written].gender = _strdup("");
            }
            list[written].language = _strdup("");
            ISpDataKey_Release(attrs);
        } else {
            list[written].name = _strdup("");
            list[written].language = _strdup("");
            list[written].gender = _strdup("");
        }
        ISpObjectToken_Release(token);
        written++;
    }

    IEnumSpObjectTokens_Release(enumTokens);
    ISpObjectTokenCategory_Release(cat);
    if (needUninit) CoUninitialize();
    *out_voices = list;
    *out_count = (int)written;
    return 0;
}

void wox_win_speech_free_voices(wox_win_speech_voice_t *voices, int count) {
    if (!voices) {
        return;
    }
    for (int i = 0; i < count; i++) {
        free(voices[i].id);
        free(voices[i].name);
        free(voices[i].language);
        free(voices[i].gender);
    }
    free(voices);
}

int wox_win_speech_speak(const wchar_t *text, const wchar_t *voice_id, long rate, unsigned short volume) {
    if (!text || text[0] == L'\0') {
        return -1;
    }
    if (ensure_voice() != 0) {
        return -2;
    }
    if (voice_id && voice_id[0] != L'\0') {
        ISpObjectToken *token = NULL;
        if (SUCCEEDED(CoCreateInstance(&CLSID_SpObjectToken, NULL, CLSCTX_ALL, &IID_ISpObjectToken, (void **)&token)) && token) {
            if (SUCCEEDED(ISpObjectToken_SetId(token, NULL, voice_id, FALSE))) {
                ISpVoice_SetVoice(g_voice, token);
            }
            ISpObjectToken_Release(token);
        }
    }
    ISpVoice_SetRate(g_voice, rate);
    ISpVoice_SetVolume(g_voice, volume);
    HRESULT hr = ISpVoice_Speak(g_voice, text, SPF_ASYNC | SPF_PURGEBEFORESPEAK, NULL);
    return SUCCEEDED(hr) ? 0 : -3;
}

int wox_win_speech_stop(void) {
    if (!g_voice) {
        return 0;
    }
    HRESULT hr = ISpVoice_Speak(g_voice, L"", SPF_ASYNC | SPF_PURGEBEFORESPEAK, NULL);
    return SUCCEEDED(hr) ? 0 : -1;
}
