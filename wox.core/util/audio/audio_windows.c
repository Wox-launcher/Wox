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
#include "video_frame.h"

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
    volatile LONG references;
    int video;
    volatile LONGLONG seek_hns;
    SRWLOCK frame_lock;
    uint8_t *frame;
    int frame_width, frame_height;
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

// Request RGB32 only for sessions that consume video frames. The normal
// audio-only reader never pays for a video decoder or colour conversion.
static HRESULT open_reader(WoxWinMediaSession *s, IMFSourceReader **reader) {
    IMFAttributes *attrs = NULL;
    if (s->video) {
        typedef HRESULT (WINAPI *CreateAttrs)(IMFAttributes **, UINT32);
        CreateAttrs create = (CreateAttrs)GetProcAddress(g_mf.mod_mfplat, "MFCreateAttributes");
        if (!create || FAILED(create(&attrs, 1))) return E_FAIL;
        IMFAttributes_SetUINT32(attrs, &MF_SOURCE_READER_ENABLE_VIDEO_PROCESSING, TRUE);
    }
    HRESULT hr = g_mf.fn_MFCreateSourceReaderFromURL(s->source_w, attrs, reader);
    if (attrs) IMFAttributes_Release(attrs);
    return hr;
}

static HRESULT select_video(IMFSourceReader *reader, DWORD *index) {
    IMFMediaType *rgb = NULL;
    HRESULT hr = g_mf.fn_MFCreateMediaType(&rgb);
    if (FAILED(hr)) return hr;
    IMFMediaType_SetGUID(rgb, &MF_MT_MAJOR_TYPE, &MFMediaType_Video);
    IMFMediaType_SetGUID(rgb, &MF_MT_SUBTYPE, &MFVideoFormat_RGB32);
    IMFSourceReader_SetStreamSelection(reader, (DWORD)MF_SOURCE_READER_ALL_STREAMS, FALSE);
    hr = IMFSourceReader_SetStreamSelection(reader, (DWORD)MF_SOURCE_READER_FIRST_VIDEO_STREAM, TRUE);
    if (SUCCEEDED(hr)) hr = IMFSourceReader_SetCurrentMediaType(reader, (DWORD)MF_SOURCE_READER_FIRST_VIDEO_STREAM, NULL, rgb);
    IMFMediaType_Release(rgb);
    if (FAILED(hr)) return hr;
    // ANY_STREAM returns physical indices, not the special FIRST_* aliases.
    for (DWORD i = 0; i < 256; i++) {
        BOOL selected = FALSE;
        if (FAILED(IMFSourceReader_GetStreamSelection(reader, i, &selected))) break;
        if (selected) {
            *index = i;
            return S_OK;
        }
    }
    return E_FAIL;
}

// MF may return bottom-up RGB. Validate each current frame size before copying
// because a single file can change media type during playback.
static void store_frame(WoxWinMediaSession *s, IMFSourceReader *reader, DWORD index, IMFSample *sample) {
    IMFMediaType *type = NULL;
    if (FAILED(IMFSourceReader_GetCurrentMediaType(reader, index, &type))) return;
    UINT64 size = 0;
    UINT32 stride = 0;
    IMFMediaType_GetUINT64(type, &MF_MT_FRAME_SIZE, &size);
    IMFMediaType_GetUINT32(type, &MF_MT_DEFAULT_STRIDE, &stride);
    IMFMediaType_Release(type);
    UINT32 w = size >> 32, h = (UINT32)size;
    if (!w || !h || w > 32768 || h > 32768) return;
    LONG pitch = stride ? (LONG)stride : -(LONG)(w * 4);
    if (pitch == LONG_MIN || abs(pitch) < w * 4) return;
    IMFMediaBuffer *buffer = NULL;
    if (FAILED(IMFSample_ConvertToContiguousBuffer(sample, &buffer))) return;
    BYTE *pixels = NULL;
    DWORD len = 0;
    if (SUCCEEDED(IMFMediaBuffer_Lock(buffer, &pixels, NULL, &len))) {
        if (pixels && (UINT64)abs(pitch) * h <= len) {
            if (pitch < 0) pixels += (h-1) * abs(pitch);
            int tw, th;
            uint8_t *frame = wox_copy_frame(pixels, w, h, pitch, 1, &tw, &th);
            if (frame) {
                AcquireSRWLockExclusive(&s->frame_lock);
                free(s->frame);
                s->frame = frame;
                s->frame_width = tw;
                s->frame_height = th;
                ReleaseSRWLockExclusive(&s->frame_lock);
            }
        }
        IMFMediaBuffer_Unlock(buffer);
    }
    IMFMediaBuffer_Release(buffer);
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

    DWORD videoIndex = (DWORD)-1;
    BOOL hasAudio = TRUE;
    UINT32 channels = 2, sampleRate = 44100, bufferFrames = 0;
    hr = open_reader(s, &reader);
    if (FAILED(hr) || !reader) {
        woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_ERROR, "failed to open audio stream");
        goto cleanup;
    }

    PROPVARIANT var;
    PropVariantInit(&var);
    if (SUCCEEDED(IMFSourceReader_GetPresentationAttribute(reader, (DWORD)MF_SOURCE_READER_MEDIASOURCE, &MF_PD_DURATION, &var))) {
        if (var.vt == VT_UI8) {
            s->duration_hns = (LONGLONG)var.uhVal.QuadPart;
        }
        PropVariantClear(&var);
    }

    if (s->video) {
        if (FAILED(select_video(reader, &videoIndex))) goto err_setup;
        hasAudio = SUCCEEDED(IMFSourceReader_SetStreamSelection(reader, (DWORD)MF_SOURCE_READER_FIRST_AUDIO_STREAM, TRUE));
        if (!hasAudio) goto ready;
    }
    hr = g_mf.fn_MFCreateMediaType(&pcmType);
    if (FAILED(hr)) goto err_setup;
    IMFMediaType_SetGUID(pcmType, &MF_MT_MAJOR_TYPE, &MFMediaType_Audio);
    IMFMediaType_SetGUID(pcmType, &MF_MT_SUBTYPE, &MFAudioFormat_Float);

    hr = IMFSourceReader_SetCurrentMediaType(reader, (DWORD)MF_SOURCE_READER_FIRST_AUDIO_STREAM, NULL, pcmType);
    if (FAILED(hr)) goto err_setup;

    hr = IMFSourceReader_GetCurrentMediaType(reader, (DWORD)MF_SOURCE_READER_FIRST_AUDIO_STREAM, &actualType);
    if (FAILED(hr)) goto err_setup;


    IMFMediaType_GetUINT32(actualType, &MF_MT_AUDIO_NUM_CHANNELS, &channels);
    IMFMediaType_GetUINT32(actualType, &MF_MT_AUDIO_SAMPLES_PER_SECOND, &sampleRate);
    if (channels == 0) channels = 2;
    if (sampleRate == 0) sampleRate = 44100;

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


    hr = IAudioClient_GetBufferSize(audioClient, &bufferFrames);
    if (FAILED(hr) || bufferFrames == 0) goto err_setup;

    hr = IAudioClient_GetService(audioClient, &IID_IAudioRenderClient_Local, (void **)&renderClient);
    if (FAILED(hr)) goto err_setup;

ready:
    if (hasAudio) hr = IAudioClient_Start(audioClient);
    if (FAILED(hr)) goto err_setup;

    BOOL wasPaused = FALSE;
    BOOL needFrame = s->video;
    LONGLONG target = 0;
    ULONGLONG startMs = GetTickCount64();
    if (!s->paused) woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_PLAYING, NULL);
    while (!InterlockedCompareExchange(&s->stopped, 0, 0)) {
        LONGLONG seek = InterlockedExchange64(&s->seek_hns, -1);
        if (seek >= 0) {
            PROPVARIANT at;
            PropVariantInit(&at);
            at.vt = VT_I8;
            at.hVal.QuadPart = seek;
            if (FAILED(IMFSourceReader_SetCurrentPosition(reader, &GUID_NULL, &at))) goto err_setup;
            if (hasAudio) {
                IAudioClient_Stop(audioClient);
                IAudioClient_Reset(audioClient);
                if (!wasPaused) IAudioClient_Start(audioClient);
            }
            target = s->position_hns = seek;
            startMs = GetTickCount64() - seek / 10000;
            needFrame = s->video;
        }
        if (InterlockedCompareExchange(&s->paused, 0, 0) && !needFrame) {
            if (!wasPaused) {
                if (hasAudio) IAudioClient_Stop(audioClient);
                wasPaused = TRUE;
                woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_PAUSED, NULL);
            }
            Sleep(30);
            continue;
        }
        if (wasPaused && !s->paused) {
            startMs = GetTickCount64() - s->position_hns / 10000;
            if (hasAudio) IAudioClient_Start(audioClient);
            wasPaused = FALSE;
            woxWinAudioOnState(s->session_id, WOX_WIN_AUDIO_PLAYING, NULL);
        }

        DWORD flags = 0;
        LONGLONG ts = 0;
        IMFSample *sample = NULL;
        DWORD streamIndex = 0;
        DWORD stream = s->video ? (DWORD)MF_SOURCE_READER_ANY_STREAM : (DWORD)MF_SOURCE_READER_FIRST_AUDIO_STREAM;
        hr = IMFSourceReader_ReadSample(reader, stream, 0, &streamIndex, &flags, &ts, &sample);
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
        // Seeking may land on a much earlier key frame. Decode up to the
        // requested timestamp without presenting stale frames or audio.
        if (ts < target || (s->paused && streamIndex != videoIndex)) {
            IMFSample_Release(sample);
            continue;
        }
        s->position_hns = ts;
        if (s->video && streamIndex == videoIndex) {
            // Audio playback is paced by WASAPI. Silent movies need a clock too.
            while (!needFrame && !s->stopped && !s->paused && s->seek_hns < 0 &&
                   (LONGLONG)(GetTickCount64() - startMs) < ts / 10000) Sleep(3);
            store_frame(s, reader, videoIndex, sample);
            needFrame = FALSE;
            IMFSample_Release(sample);
            continue;
        }
        if (!hasAudio) {
            IMFSample_Release(sample);
            continue;
        }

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

// A completion callback may stop its own worker. Release the session only
// after both the native worker and the Go handle have relinquished ownership.
static void release_session(WoxWinMediaSession *s) {
    if (InterlockedDecrement(&s->references) != 0) return;
    free(s->frame);
    free(s->source_w);
    free(s);
}

static DWORD WINAPI run_media_worker(LPVOID arg) {
    DWORD result = media_worker(arg);
    release_session(arg);
    return result;
}

void *wox_win_media_start(uint64_t session_id, const char *source, float volume, int loop, int spectrum_bands, int paused, int video, char *err_buf, int err_len) {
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
    s->video = video;
    s->paused = paused;
    s->seek_hns = -1;
    InitializeSRWLock(&s->frame_lock);
    s->spectrum_bands = spectrum_bands;
    s->references = 2;
    HANDLE thread = CreateThread(NULL, 0, run_media_worker, s, 0, NULL);
    if (!thread) {
        free(s->source_w);
        free(s);
        if (err_buf && err_len > 0) snprintf(err_buf, (size_t)err_len, "failed to start audio thread");
        return NULL;
    }
    CloseHandle(thread);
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
    release_session(s);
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

int wox_media_seek(void *handle, double seconds) {
    WoxWinMediaSession *s = handle;
    InterlockedExchange64(&s->seek_hns, (LONGLONG)(seconds * 10000000));
    return 1;
}

// Transfer ownership to the consumer. When decoding outruns rendering, the
// worker replaces only the unconsumed frame instead of queueing frames.
uint8_t *wox_media_frame(void *handle, int *width, int *height) {
    WoxWinMediaSession *s = handle;
    AcquireSRWLockExclusive(&s->frame_lock);
    uint8_t *frame = s->frame;
    *width = s->frame_width;
    *height = s->frame_height;
    s->frame = NULL;
    ReleaseSRWLockExclusive(&s->frame_lock);
    return frame;
}
