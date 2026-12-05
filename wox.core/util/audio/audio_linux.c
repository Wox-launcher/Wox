//go:build linux

#define _GNU_SOURCE
#include <dlfcn.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "audio_linux.h"

extern void woxLinuxAudioOnState(uint64_t sessionID, int stateCode, char *errMsg);

typedef void *gpointer;
typedef int gboolean;
typedef int64_t gint64;
typedef uint64_t guint64;
typedef uint32_t guint;
typedef int gint;
typedef void (*GCallback)(void);

typedef struct _GstElement GstElement;
typedef struct _GstBus GstBus;
typedef struct _GstMessage GstMessage;
typedef struct _GError {
    uint32_t domain;
    gint code;
    char *message;
} GError;

#define GST_STATE_NULL    1
#define GST_STATE_READY   2
#define GST_STATE_PAUSED  3
#define GST_STATE_PLAYING 4

#define GST_FORMAT_TIME 3
#define GST_SEEK_FLAG_FLUSH (1 << 0)

#define GST_MESSAGE_EOS           (1 << 1)
#define GST_MESSAGE_ERROR         (1 << 2)
#define GST_MESSAGE_STATE_CHANGED (1 << 6)
#define GST_MESSAGE_BUFFERING     (1 << 8)
#define GST_MESSAGE_ANY           0xffffffffu

typedef struct {
    int loaded;
    int init_ok;
    void *lib_gst;
    void *lib_gobj;
    void *lib_glib;

    gboolean (*gst_init_check)(int *argc, char ***argv, GError **err);
    GstElement *(*gst_element_factory_make)(const char *factoryname, const char *name);
    gint (*gst_element_set_state)(GstElement *element, gint state);
    gboolean (*gst_element_query_position)(GstElement *element, gint format, gint64 *cur);
    gboolean (*gst_element_query_duration)(GstElement *element, gint format, gint64 *duration);
    gboolean (*gst_element_seek_simple)(GstElement *element, gint format, gint seek_flags, gint64 seek_pos);
    GstBus *(*gst_element_get_bus)(GstElement *element);
    GstMessage *(*gst_bus_timed_pop_filtered)(GstBus *bus, guint64 timeout, guint types);
    guint (*gst_message_get_type)(GstMessage *msg);
    void (*gst_message_parse_error)(GstMessage *msg, GError **err, char **debug);
    void (*gst_message_parse_state_changed)(GstMessage *msg, gint *oldstate, gint *newstate, gint *pending);
    void (*gst_message_unref)(GstMessage *msg);
    void (*gst_object_unref)(gpointer obj);

    void (*g_object_set)(gpointer object, const char *first_property_name, ...);
    void (*g_error_free)(GError *err);
    void (*g_free)(gpointer mem);
} GstAPI;

static pthread_mutex_t g_gst_lock = PTHREAD_MUTEX_INITIALIZER;
static GstAPI g_gst = {0};

static int ensure_gst_loaded(char *err_buf, int err_len) {
    pthread_mutex_lock(&g_gst_lock);
    if (g_gst.loaded) {
        int ok = g_gst.init_ok;
        pthread_mutex_unlock(&g_gst_lock);
        if (!ok && err_buf && err_len > 0) {
            snprintf(err_buf, (size_t)err_len, "GStreamer runtime is unavailable");
        }
        return ok ? 0 : -1;
    }
    g_gst.loaded = 1;
    g_gst.lib_gst = dlopen("libgstreamer-1.0.so.0", RTLD_LAZY | RTLD_LOCAL);
    g_gst.lib_gobj = dlopen("libgobject-2.0.so.0", RTLD_LAZY | RTLD_LOCAL);
    g_gst.lib_glib = dlopen("libglib-2.0.so.0", RTLD_LAZY | RTLD_LOCAL);
    if (!g_gst.lib_gst || !g_gst.lib_gobj || !g_gst.lib_glib) {
        pthread_mutex_unlock(&g_gst_lock);
        if (err_buf && err_len > 0) {
            snprintf(err_buf, (size_t)err_len, "libgstreamer-1.0.so.0 is not installed");
        }
        return -1;
    }

    g_gst.gst_init_check = dlsym(g_gst.lib_gst, "gst_init_check");
    g_gst.gst_element_factory_make = dlsym(g_gst.lib_gst, "gst_element_factory_make");
    g_gst.gst_element_set_state = dlsym(g_gst.lib_gst, "gst_element_set_state");
    g_gst.gst_element_query_position = dlsym(g_gst.lib_gst, "gst_element_query_position");
    g_gst.gst_element_query_duration = dlsym(g_gst.lib_gst, "gst_element_query_duration");
    g_gst.gst_element_seek_simple = dlsym(g_gst.lib_gst, "gst_element_seek_simple");
    g_gst.gst_element_get_bus = dlsym(g_gst.lib_gst, "gst_element_get_bus");
    g_gst.gst_bus_timed_pop_filtered = dlsym(g_gst.lib_gst, "gst_bus_timed_pop_filtered");
    g_gst.gst_message_parse_error = dlsym(g_gst.lib_gst, "gst_message_parse_error");
    g_gst.gst_message_parse_state_changed = dlsym(g_gst.lib_gst, "gst_message_parse_state_changed");
    g_gst.gst_message_unref = dlsym(g_gst.lib_gst, "gst_mini_object_unref");
    g_gst.gst_object_unref = dlsym(g_gst.lib_gst, "gst_object_unref");

    g_gst.g_object_set = dlsym(g_gst.lib_gobj, "g_object_set");
    g_gst.g_error_free = dlsym(g_gst.lib_glib, "g_error_free");
    g_gst.g_free = dlsym(g_gst.lib_glib, "g_free");

    if (!g_gst.gst_init_check || !g_gst.gst_element_factory_make || !g_gst.gst_element_set_state ||
        !g_gst.gst_element_get_bus || !g_gst.gst_bus_timed_pop_filtered || !g_gst.g_object_set ||
        !g_gst.gst_object_unref) {
        pthread_mutex_unlock(&g_gst_lock);
        if (err_buf && err_len > 0) {
            snprintf(err_buf, (size_t)err_len, "required GStreamer symbols not found");
        }
        return -1;
    }

    GError *err = NULL;
    if (!g_gst.gst_init_check(NULL, NULL, &err)) {
        if (err_buf && err_len > 0) {
            snprintf(err_buf, (size_t)err_len, "%s", (err && err->message) ? err->message : "gst_init_check failed");
        }
        if (err && g_gst.g_error_free) g_gst.g_error_free(err);
        pthread_mutex_unlock(&g_gst_lock);
        return -1;
    }
    g_gst.init_ok = 1;
    pthread_mutex_unlock(&g_gst_lock);
    return 0;
}

typedef struct {
    uint64_t session_id;
    GstElement *pipeline;
    GstBus *bus;
    int loop;
    volatile int stopped;
    pthread_t thread;
} WoxLinuxMediaSession;

// GstMessage's GstMiniObject + type field is at offset 0..sizeof(GstMiniObject); read via struct or avoid macro:
// In GStreamer 1.x, GstMessage has uint32_t type right after GstMiniObject (which is 8+8+8+8+8+... on 64-bit).
// Safer: inspect GST_MESSAGE_TYPE via bus filter calls or parse_state_changed/parse_error.
static void *poll_bus(void *arg) {
    WoxLinuxMediaSession *s = (WoxLinuxMediaSession *)arg;
    while (!s->stopped) {
        GstMessage *msg = g_gst.gst_bus_timed_pop_filtered(
            s->bus,
            100000000ULL, // 100ms
            GST_MESSAGE_EOS | GST_MESSAGE_ERROR | GST_MESSAGE_STATE_CHANGED
        );
        if (!msg) continue;

        // Check EOS/ERROR/STATE_CHANGED safely via a small probe:
        // Actually in GstMessage (GStreamer 1.0), GstMiniObject is 64 bytes on 64-bit, followed by GstMessageType (uint32).
        // Instead of relying on struct layout, pop ERROR, EOS, STATE_CHANGED separately or check:
        // Since timed_pop_filtered returned a message matching the mask, we can pop non-blocking by type,
        // OR dispatch state changes conservatively. Let's unref and do 3 non-blocking pops in the loop below.
        if (g_gst.gst_message_unref) g_gst.gst_message_unref(msg);
        break;
    }
    while (!s->stopped) {
        GstMessage *errMsg = g_gst.gst_bus_timed_pop_filtered(s->bus, 0, GST_MESSAGE_ERROR);
        if (errMsg) {
            GError *err = NULL;
            char *dbg = NULL;
            if (g_gst.gst_message_parse_error) {
                g_gst.gst_message_parse_error(errMsg, &err, &dbg);
            }
            const char *txt = (err && err->message) ? err->message : "stream playback failed";
            woxLinuxAudioOnState(s->session_id, WOX_LINUX_AUDIO_ERROR, (char *)txt);
            if (err && g_gst.g_error_free) g_gst.g_error_free(err);
            if (dbg && g_gst.g_free) g_gst.g_free(dbg);
            if (g_gst.gst_message_unref) g_gst.gst_message_unref(errMsg);
            continue;
        }
        GstMessage *eosMsg = g_gst.gst_bus_timed_pop_filtered(s->bus, 0, GST_MESSAGE_EOS);
        if (eosMsg) {
            if (g_gst.gst_message_unref) g_gst.gst_message_unref(eosMsg);
            if (s->loop && g_gst.gst_element_seek_simple) {
                g_gst.gst_element_seek_simple(s->pipeline, GST_FORMAT_TIME, GST_SEEK_FLAG_FLUSH, 0);
                g_gst.gst_element_set_state(s->pipeline, GST_STATE_PLAYING);
            } else {
                woxLinuxAudioOnState(s->session_id, WOX_LINUX_AUDIO_ENDED, NULL);
            }
            continue;
        }
        GstMessage *stMsg = g_gst.gst_bus_timed_pop_filtered(s->bus, 50000000ULL, GST_MESSAGE_STATE_CHANGED);
        if (stMsg) {
            gint oldst = 0, newst = 0, pend = 0;
            if (g_gst.gst_message_parse_state_changed) {
                g_gst.gst_message_parse_state_changed(stMsg, &oldst, &newst, &pend);
                if (newst == GST_STATE_PLAYING) {
                    woxLinuxAudioOnState(s->session_id, WOX_LINUX_AUDIO_PLAYING, NULL);
                } else if (newst == GST_STATE_PAUSED) {
                    woxLinuxAudioOnState(s->session_id, WOX_LINUX_AUDIO_PAUSED, NULL);
                }
            }
            if (g_gst.gst_message_unref) g_gst.gst_message_unref(stMsg);
        }
    }
    return NULL;
}

void *wox_linux_media_start(uint64_t session_id, const char *source, float volume, int loop, int spectrum_bands, char *err_buf, int err_len) {
    (void)spectrum_bands;
    if (ensure_gst_loaded(err_buf, err_len) != 0) {
        return NULL;
    }
    GstElement *pipeline = g_gst.gst_element_factory_make("playbin", NULL);
    if (!pipeline) {
        if (err_buf && err_len > 0) snprintf(err_buf, (size_t)err_len, "failed to create GStreamer playbin");
        return NULL;
    }

    char *uri = NULL;
    if (strncmp(source, "http://", 7) == 0 || strncmp(source, "https://", 8) == 0 || strncmp(source, "file://", 7) == 0) {
        uri = strdup(source);
    } else {
        size_t len = strlen(source) + 8;
        uri = malloc(len);
        snprintf(uri, len, "file://%s", source);
    }

    double vol = volume < 0.0f ? 0.0 : (volume > 1.0f ? 1.0 : (double)volume);
    g_gst.g_object_set(pipeline, "uri", uri, "volume", vol, NULL);
    free(uri);

    WoxLinuxMediaSession *s = calloc(1, sizeof(WoxLinuxMediaSession));
    s->session_id = session_id;
    s->pipeline = pipeline;
    s->bus = g_gst.gst_element_get_bus(pipeline);
    s->loop = loop;

    pthread_create(&s->thread, NULL, poll_bus, s);
    g_gst.gst_element_set_state(pipeline, GST_STATE_PLAYING);
    return s;
}

void wox_linux_media_pause(void *handle) {
    if (!handle) return;
    WoxLinuxMediaSession *s = (WoxLinuxMediaSession *)handle;
    g_gst.gst_element_set_state(s->pipeline, GST_STATE_PAUSED);
}

void wox_linux_media_resume(void *handle) {
    if (!handle) return;
    WoxLinuxMediaSession *s = (WoxLinuxMediaSession *)handle;
    g_gst.gst_element_set_state(s->pipeline, GST_STATE_PLAYING);
}

void wox_linux_media_stop(void *handle) {
    if (!handle) return;
    WoxLinuxMediaSession *s = (WoxLinuxMediaSession *)handle;
    s->stopped = 1;
    pthread_join(s->thread, NULL);
    g_gst.gst_element_set_state(s->pipeline, GST_STATE_NULL);
    if (s->bus) g_gst.gst_object_unref(s->bus);
    if (s->pipeline) g_gst.gst_object_unref(s->pipeline);
    free(s);
}

void wox_linux_media_set_volume(void *handle, float volume) {
    if (!handle) return;
    WoxLinuxMediaSession *s = (WoxLinuxMediaSession *)handle;
    double vol = volume < 0.0f ? 0.0 : (volume > 1.0f ? 1.0 : (double)volume);
    g_gst.g_object_set(s->pipeline, "volume", vol, NULL);
}

double wox_linux_media_position(void *handle) {
    if (!handle || !g_gst.gst_element_query_position) return 0;
    WoxLinuxMediaSession *s = (WoxLinuxMediaSession *)handle;
    gint64 pos = 0;
    if (g_gst.gst_element_query_position(s->pipeline, GST_FORMAT_TIME, &pos) && pos > 0) {
        return (double)pos / 1e9;
    }
    return 0;
}

double wox_linux_media_duration(void *handle) {
    if (!handle || !g_gst.gst_element_query_duration) return 0;
    WoxLinuxMediaSession *s = (WoxLinuxMediaSession *)handle;
    gint64 dur = 0;
    if (g_gst.gst_element_query_duration(s->pipeline, GST_FORMAT_TIME, &dur) && dur > 0) {
        return (double)dur / 1e9;
    }
    return 0;
}
