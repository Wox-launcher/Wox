//go:build windows

#define COBJMACROS
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <mmdeviceapi.h>
#include <audioclient.h>
#include <mfapi.h>
#include <mfidl.h>
#include <mfreadwrite.h>
#include <mferror.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "audio_windows.h"

extern void woxWinAudioOnState(uint64_t sessionID, int stateCode, char *errMsg);
extern void woxWinAudioOnPCM(uint64_t sessionID, float *samples, int count, int sampleRate);

static const CLSID CLSID_MMDeviceEnumerator_Local = {0xbcde0395, 0xe52f, 0x467c, {0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}};
static const IID IID_IMMDeviceEnumerator_Local    = {0xa95664d2, 0x9614, 0x4f35, {0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}};
static const IID IID_IAudioClient_Local           = {0x1cb9ad4c, 0xdbfa, 0x4c32, {0xb1, 0x78, 0xc2, 0xf5, 0x68, 0xa7, 0x03, 0xb2}};
static const IID IID_IAudioRenderClient_Local     = {0xf294acfc, 0x3146, 0x4483, {0xa7, 0xbf, 0xad, 0xdc, 0xa7, 0xc2, 0x60, 0xe2}};

typedef struct {
    uint64_t session_id;
    wchar_t *source_w;
    volatile LONG paused;
    volatile LONG stopped;
    volatile LONG volume_milli;
    int loop;
    int spectrum_bands;
    volatile LONGLONG position_hns;
    volatile LONGLONG duration_hns;
    HANDLE thread;
} WoxWinMediaSession;

static wchar_t *utf8_to_wide(const char *s) {
    if (!s) return NULL;
    int needed = MultiByteToWideChar(CP_UTF8, 0, s, -1, NULL, 0);
    if (needed <= 0) return NULL;
    wchar_t *w = (wchar_t *)calloc((size_t)needed, sizeof(wchar_t));
    if (!w) return NULL;
    MultiByteToWideChar(CP_UTF8, 0, s, -1, w, needed);
    return w;
}

typedef HRESULT (WINAPI *PFN_MFStartup)(ULONG Version, DWORD dwFlags);
typedef HRESULT (WINAPI *PFN_MFShutdown)(void);
typedef HRESULT (WINAPI *PFN_MFCreateMediaType)(IMFMediaType **ppMFType);
typedef HRESULT (WINAPI *PFN_MFCreateSourceReaderFromURL)(LPCWSTR pwszURL, IMFAttributes *pAttributes, IMFSourceReader **ppSourceReader);

typedef struct {
    int loaded;
    int init_ok;
    HMODULE mod_mfplat;
    HMODULE mod_mfreadwrite;
    PFN_MFStartup fn_MFStartup;
    PFN_MFShutdown fn_MFShutdown;
    PFN_MFCreateMediaType fn_MFCreateMediaType;
    PFN_MFCreateSourceReaderFromURL fn_MFCreateSourceReaderFromURL;
} WoxWinMFAPI;

static INIT_ONCE g_mf_once = INIT_ONCE_STATIC_INIT;
static WoxWinMFAPI g_mf = {0};

static BOOL CALLBACK init_mf_once_cb(PINIT_ONCE once, PVOID param, PVOID *context) {
    (void)once;
    (void)param;
    (void)context;
    g_mf.loaded = 1;
    // Load Media Foundation at runtime so Windows N/KN editions without the Media Feature Pack can still start Wox.
    g_mf.mod_mfplat = LoadLibraryW(L"mfplat.dll");
    g_mf.mod_mfreadwrite = LoadLibraryW(L"mfreadwrite.dll");
    if (!g_mf.mod_mfplat || !g_mf.mod_mfreadwrite) {
        return TRUE;
    }
    g_mf.fn_MFStartup = (PFN_MFStartup)GetProcAddress(g_mf.mod_mfplat, "MFStartup");
    g_mf.fn_MFShutdown = (PFN_MFShutdown)GetProcAddress(g_mf.mod_mfplat, "MFShutdown");
    g_mf.fn_MFCreateMediaType = (PFN_MFCreateMediaType)GetProcAddress(g_mf.mod_mfplat, "MFCreateMediaType");
    g_mf.fn_MFCreateSourceReaderFromURL = (PFN_MFCreateSourceReaderFromURL)GetProcAddress(g_mf.mod_mfreadwrite, "MFCreateSourceReaderFromURL");
    if (g_mf.fn_MFStartup && g_mf.fn_MFShutdown && g_mf.fn_MFCreateMediaType && g_mf.fn_MFCreateSourceReaderFromURL) {
        g_mf.init_ok = 1;
    }
    return TRUE;
}

static int ensure_mf_loaded(void) {
    InitOnceExecuteOnce(&g_mf_once, init_mf_once_cb, NULL, NULL);
    return g_mf.init_ok;
}

static DWORD WINAPI media_worker(LPVOID arg) {
    WoxWinMediaSession *s = (WoxWinMediaSession *)arg;
    HRESULT hr = CoInitializeEx(NULL, COINIT_MULTITHREADED);
    BOOL com_init = SUCCEEDED(hr);

    if (!ensure_mf_loaded()) {
        woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_ERROR, "Windows Media Foundation is unavailable");
        if (com_init) CoUninitialize();
        return 0;
    }

    hr = g_mf.fn_MFStartup(MF_VERSION, MFSTARTUP_NOSOCKET);
    if (FAILED(hr)) {
        woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_ERROR, "MFStartup failed");
        if (com_init) CoUninitialize();
        return 0;
    }

    IMFSourceReader *reader = NULL;
    IMFMediaType *pcmType = NULL;
    IMFMediaType *actualType = NULL;
    IMMDeviceEnumerator *enumerator = NULL;
    IMMDevice *device = NULL;
    IAudioClient *audioClient = NULL;
    IAudioRenderClient *renderClient = NULL;
    WAVEFORMATEX *mixFmt = NULL;
    float *monoBuf = NULL;

    hr = g_mf.fn_MFCreateSourceReaderFromURL(s->source_w, NULL, &reader);
    if (FAILED(hr) || !reader) {
        woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_ERROR, "failed to open audio stream");
        goto cleanup;
    }

    hr = g_mf.fn_MFCreateMediaType(&pcmType);
    if (FAILED(hr)) goto err_setup;
    IMFMediaType_SetGUID(pcmType, &MF_MT_MAJOR_TYPE, &MFMediaType_Audio);
    IMFMediaType_SetGUID(pcmType, &MF_MT_SUBTYPE, &MFAudioFormat_Float);

    hr = IMFSourceReader_SetCurrentMediaType(reader, (DWORD)MF_SOURCE_READER_FIRST_AUDIO_STREAM, NULL, pcmType);
    if (FAILED(hr)) goto err_setup;

    hr = IMFSourceReader_GetCurrentMediaType(reader, (DWORD)MF_SOURCE_READER_FIRST_AUDIO_STREAM, &actualType);
    if (FAILED(hr)) goto err_setup;

    UINT32 channels = 2;
    UINT32 sampleRate = 44100;
    IMFMediaType_GetUINT32(actualType, &MF_MT_AUDIO_NUM_CHANNELS, &channels);
    IMFMediaType_GetUINT32(actualType, &MF_MT_AUDIO_SAMPLES_PER_SECOND, &sampleRate);
    if (channels == 0) channels = 2;
    if (sampleRate == 0) sampleRate = 44100;

    PROPVARIANT var;
    PropVariantInit(&var);
    if (SUCCEEDED(IMFSourceReader_GetPresentationAttribute(reader, (DWORD)MF_SOURCE_READER_MEDIASOURCE, &MF_PD_DURATION, &var))) {
        if (var.vt == VT_UI8) {
            s->duration_hns = (LONGLONG)var.uhVal.QuadPart;
        }
        PropVariantClear(&var);
    }

    hr = CoCreateInstance(&CLSID_MMDeviceEnumerator_Local, NULL, CLSCTX_ALL, &IID_IMMDeviceEnumerator_Local, (void **)&enumerator);
    if (FAILED(hr)) goto err_setup;
    hr = IMMDeviceEnumerator_GetDefaultAudioEndpoint(enumerator, eRender, eConsole, &device);
    if (FAILED(hr)) goto err_setup;
    hr = IMMDevice_Activate(device, &IID_IAudioClient_Local, CLSCTX_ALL, NULL, (void **)&audioClient);
    if (FAILED(hr)) goto err_setup;

    WAVEFORMATEXTENSIBLE wf;
    ZeroMemory(&wf, sizeof(wf));
    wf.Format.wFormatTag = WAVE_FORMAT_EXTENSIBLE;
    wf.Format.nChannels = (WORD)channels;
    wf.Format.nSamplesPerSec = sampleRate;
    wf.Format.wBitsPerSample = 32;
    wf.Format.nBlockAlign = (WORD)(channels * 4);
    wf.Format.nAvgBytesPerSec = sampleRate * wf.Format.nBlockAlign;
    wf.Format.cbSize = 22;
    wf.Samples.wValidBitsPerSample = 32;
    wf.dwChannelMask = (channels == 1) ? SPEAKER_FRONT_CENTER : (SPEAKER_FRONT_LEFT | SPEAKER_FRONT_RIGHT);
    wf.SubFormat = KSDATAFORMAT_SUBTYPE_IEEE_FLOAT;

    DWORD streamFlags = AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM | AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY;
    hr = IAudioClient_Initialize(audioClient, AUDCLNT_SHAREMODE_SHARED, streamFlags, 2000000, 0, &wf.Format, NULL);
    if (FAILED(hr)) goto err_setup;

    UINT32 bufferFrames = 0;
    hr = IAudioClient_GetBufferSize(audioClient, &bufferFrames);
    if (FAILED(hr) || bufferFrames == 0) goto err_setup;

    hr = IAudioClient_GetService(audioClient, &IID_IAudioRenderClient_Local, (void **)&renderClient);
    if (FAILED(hr)) goto err_setup;

    hr = IAudioClient_Start(audioClient);
    if (FAILED(hr)) goto err_setup;

    woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_PLAYING, NULL);

    BOOL wasPaused = FALSE;
    while (!InterlockedCompareExchange(&s->stopped, 0, 0)) {
        if (InterlockedCompareExchange(&s->paused, 0, 0)) {
            if (!wasPaused) {
                IAudioClient_Stop(audioClient);
                wasPaused = TRUE;
                woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_PAUSED, NULL);
            }
            Sleep(30);
            continue;
        }
        if (wasPaused) {
            IAudioClient_Start(audioClient);
            wasPaused = FALSE;
            woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_PLAYING, NULL);
        }

        DWORD flags = 0;
        LONGLONG ts = 0;
        IMFSample *sample = NULL;
        hr = IMFSourceReader_ReadSample(reader, (DWORD)MF_SOURCE_READER_FIRST_AUDIO_STREAM, 0, NULL, &flags, &ts, &sample);
        if (FAILED(hr)) {
            woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_ERROR, "audio read error");
            break;
        }
        if (flags & MF_SOURCE_READERF_ENDOFSTREAM) {
            if (sample) IMFSample_Release(sample);
            if (s->loop) {
                PROPVARIANT seekVar;
                PropVariantInit(&seekVar);
                seekVar.vt = VT_I8;
                seekVar.hVal.QuadPart = 0;
                IMFSourceReader_SetCurrentPosition(reader, &GUID_NULL, &seekVar);
                PropVariantClear(&seekVar);
                continue;
            }
            woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_ENDED, NULL);
            break;
        }
        if (!sample) continue;
        s->position_hns = ts;

        IMFMediaBuffer *mediaBuf = NULL;
        if (SUCCEEDED(IMFSample_ConvertToContiguousBuffer(sample, &mediaBuf)) && mediaBuf) {
            BYTE *data = NULL;
            DWORD dataLen = 0;
            if (SUCCEEDED(IMFMediaBuffer_Lock(mediaBuf, &data, NULL, &dataLen)) && data && dataLen > 0) {
                UINT32 totalFrames = dataLen / (channels * sizeof(float));
                float *srcFloats = (float *)data;
                if (s->spectrum_bands > 0 && totalFrames > 0) {
                    UINT32 monoCount = totalFrames > 1024 ? 1024 : totalFrames;
                    monoBuf = (float *)realloc(monoBuf, (size_t)monoCount * sizeof(float));
                    if (monoBuf) {
                        for (UINT32 i = 0; i < monoCount; i++) {
                            monoBuf[i] = srcFloats[i * channels];
                        }
                        woxWinAudioOnPCM(s->session_id, monoBuf, (int)monoCount, (int)sampleRate);
                    }
                }

                UINT32 offset = 0;
                while (offset < totalFrames && !InterlockedCompareExchange(&s->stopped, 0, 0)) {
                    UINT32 padding = 0;
                    if (FAILED(IAudioClient_GetCurrentPadding(audioClient, &padding))) break;
                    UINT32 avail = bufferFrames > padding ? (bufferFrames - padding) : 0;
                    if (avail == 0) {
                        Sleep(10);
                        continue;
                    }
                    UINT32 toWrite = totalFrames - offset;
                    if (toWrite > avail) toWrite = avail;
                    BYTE *dst = NULL;
                    if (SUCCEEDED(IAudioRenderClient_GetBuffer(renderClient, toWrite, &dst)) && dst) {
                        float vol = (float)InterlockedCompareExchange(&s->volume_milli, 0, 0) / 1000.0f;
                        float *dstFloats = (float *)dst;
                        UINT32 sampleCount = toWrite * channels;
                        UINT32 base = offset * channels;
                        for (UINT32 i = 0; i < sampleCount; i++) {
                            dstFloats[i] = srcFloats[base + i] * vol;
                        }
                        IAudioRenderClient_ReleaseBuffer(renderClient, toWrite, 0);
                    }
                    offset += toWrite;
                }
                IMFMediaBuffer_Unlock(mediaBuf);
            }
            IMFMediaBuffer_Release(mediaBuf);
        }
        IMFSample_Release(sample);
    }
    goto cleanup;

err_setup:
    woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_ERROR, "failed to initialize Windows audio playback");

cleanup:
    if (monoBuf) free(monoBuf);
    if (mixFmt) CoTaskMemFree(mixFmt);
    if (renderClient) IAudioRenderClient_Release(renderClient);
    if (audioClient) {
        IAudioClient_Stop(audioClient);
        IAudioClient_Release(audioClient);
    }
    if (device) IMMDevice_Release(device);
    if (enumerator) IMMDeviceEnumerator_Release(enumerator);
    if (actualType) IMFMediaType_Release(actualType);
    if (pcmType) IMFMediaType_Release(pcmType);
    if (reader) IMFSourceReader_Release(reader);
    g_mf.fn_MFShutdown();
    if (com_init) CoUninitialize();
    return 0;
}

void *wox_win_media_start(uint64_t session_id, const char *source, float volume, int loop, int spectrum_bands, char *err_buf, int err_len) {
    wchar_t *wsrc = utf8_to_wide(source);
    if (!wsrc) {
        if (err_buf && err_len > 0) snprintf(err_buf, (size_t)err_len, "invalid audio source");
        return NULL;
    }
    WoxWinMediaSession *s = (WoxWinMediaSession *)calloc(1, sizeof(WoxWinMediaSession));
    s->session_id = session_id;
    s->source_w = wsrc;
    LONG v = (LONG)((volume < 0.0f ? 0.0f : (volume > 1.0f ? 1.0f : volume)) * 1000.0f);
    s->volume_milli = v;
    s->loop = loop;
    s->spectrum_bands = spectrum_bands;
    s->thread = CreateThread(NULL, 0, media_worker, s, 0, NULL);
    if (!s->thread) {
        free(s->source_w);
        free(s);
        if (err_buf && err_len > 0) snprintf(err_buf, (size_t)err_len, "failed to start audio thread");
        return NULL;
    }
    return s;
}

void wox_win_media_pause(void *handle) {
    if (!handle) return;
    WoxWinMediaSession *s = (WoxWinMediaSession *)handle;
    InterlockedExchange(&s->paused, 1);
}

void wox_win_media_resume(void *handle) {
    if (!handle) return;
    WoxWinMediaSession *s = (WoxWinMediaSession *)handle;
    InterlockedExchange(&s->paused, 0);
}

void wox_win_media_stop(void *handle) {
    if (!handle) return;
    WoxWinMediaSession *s = (WoxWinMediaSession *)handle;
    InterlockedExchange(&s->stopped, 1);
    if (s->thread) {
        WaitForSingleObject(s->thread, 5000);
        CloseHandle(s->thread);
    }
    free(s->source_w);
    free(s);
}

void wox_win_media_set_volume(void *handle, float volume) {
    if (!handle) return;
    WoxWinMediaSession *s = (WoxWinMediaSession *)handle;
    LONG v = (LONG)((volume < 0.0f ? 0.0f : (volume > 1.0f ? 1.0f : volume)) * 1000.0f);
    InterlockedExchange(&s->volume_milli, v);
}

double wox_win_media_position(void *handle) {
    if (!handle) return 0;
    WoxWinMediaSession *s = (WoxWinMediaSession *)handle;
    return (double)s->position_hns / 10000000.0;
}

double wox_win_media_duration(void *handle) {
    if (!handle) return 0;
    WoxWinMediaSession *s = (WoxWinMediaSession *)handle;
    return (double)s->duration_hns / 10000000.0;
}
