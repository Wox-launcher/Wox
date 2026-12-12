//go:build linux

#define _GNU_SOURCE
#include <dlfcn.h>
#include <pthread.h>
#include <stdatomic.h>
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

#define GST_MESSAGE_EOS           (1 << 0)
#define GST_MESSAGE_ERROR         (1 << 1)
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
    gpointer (*gst_message_get_structure)(GstMessage *);
    gboolean (*gst_structure_has_name)(gpointer, const char *);
    gint (*gst_element_get_state)(GstElement *, gint *, gint *, guint64);
    GstElement * (*gst_parse_bin_from_description)(const char *, gboolean, GError **);
    GstElement * (*gst_bin_get_by_name)(GstElement *, const char *);
    gpointer (*gst_sample_get_caps)(gpointer);
    gpointer (*gst_sample_get_buffer)(gpointer);
    gpointer (*gst_caps_get_structure)(gpointer, guint);
    gboolean (*gst_structure_get_int)(gpointer, const char *, int *);
    size_t (*gst_buffer_get_size)(gpointer);
    size_t (*gst_buffer_extract)(gpointer, size_t, gpointer, size_t);
    void (*g_object_get)(gpointer, const char *, ...);
    void (*gst_message_parse_error)(GstMessage *msg, GError **err, char **debug);
    void (*gst_message_parse_state_changed)(GstMessage *msg, gint *oldstate, gint *newstate, gint *pending);
    void (*gst_mini_object_unref)(gpointer obj);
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

    g_gst.gst_message_get_structure = dlsym(g_gst.lib_gst, "gst_message_get_structure");
    g_gst.gst_structure_has_name = dlsym(g_gst.lib_gst, "gst_structure_has_name");
    g_gst.gst_element_get_state = dlsym(g_gst.lib_gst, "gst_element_get_state");
    g_gst.gst_parse_bin_from_description = dlsym(g_gst.lib_gst, "gst_parse_bin_from_description");
    g_gst.gst_bin_get_by_name = dlsym(g_gst.lib_gst, "gst_bin_get_by_name");
    g_gst.gst_sample_get_caps = dlsym(g_gst.lib_gst, "gst_sample_get_caps");
    g_gst.gst_sample_get_buffer = dlsym(g_gst.lib_gst, "gst_sample_get_buffer");
    g_gst.gst_caps_get_structure = dlsym(g_gst.lib_gst, "gst_caps_get_structure");
    g_gst.gst_structure_get_int = dlsym(g_gst.lib_gst, "gst_structure_get_int");
    g_gst.gst_buffer_get_size = dlsym(g_gst.lib_gst, "gst_buffer_get_size");
    g_gst.gst_buffer_extract = dlsym(g_gst.lib_gst, "gst_buffer_extract");
    g_gst.g_object_get = dlsym(g_gst.lib_gobj, "g_object_get");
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
    g_gst.gst_mini_object_unref = dlsym(g_gst.lib_gst, "gst_mini_object_unref");
    g_gst.gst_object_unref = dlsym(g_gst.lib_gst, "gst_object_unref");

    g_gst.g_object_set = dlsym(g_gst.lib_gobj, "g_object_set");
    g_gst.g_error_free = dlsym(g_gst.lib_glib, "g_error_free");
    g_gst.g_free = dlsym(g_gst.lib_glib, "g_free");

    if (!g_gst.gst_init_check || !g_gst.gst_element_factory_make || !g_gst.gst_element_set_state ||
        !g_gst.gst_element_get_bus || !g_gst.gst_bus_timed_pop_filtered || !g_gst.g_object_set ||
        !g_gst.gst_object_unref || !g_gst.gst_mini_object_unref || !g_gst.gst_message_get_structure ||
        !g_gst.gst_structure_has_name || !g_gst.gst_element_get_state) {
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
    atomic_int stopped;
    GstElement *frames;
    gpointer last_sample;
    pthread_t thread;
} WoxLinuxMediaSession;

// Filter once per iteration. Separate filtered pops discard queued messages of
// other types, including a pending end-of-stream or decoder failure.
static void *poll_bus(void *arg) {
    WoxLinuxMediaSession *s = arg;
    int previous = GST_STATE_NULL;
    while (!s->stopped) {
        GstMessage *msg = g_gst.gst_bus_timed_pop_filtered(s->bus, 50000000ULL, GST_MESSAGE_EOS | GST_MESSAGE_ERROR);
        if (msg) {
            gpointer fields = g_gst.gst_message_get_structure(msg);
            if (fields && g_gst.gst_structure_has_name(fields, "GstMessageError")) {
                woxLinuxAudioOnState(s->session_id, WOX_LINUX_AUDIO_ERROR, "stream playback failed");
            } else if (s->loop && g_gst.gst_element_seek_simple) {
                g_gst.gst_element_seek_simple(s->pipeline, GST_FORMAT_TIME, GST_SEEK_FLAG_FLUSH, 0);
            } else {
                woxLinuxAudioOnState(s->session_id, WOX_LINUX_AUDIO_ENDED, NULL);
            }
            g_gst.gst_mini_object_unref(msg);
        }
        int state = GST_STATE_NULL;
        g_gst.gst_element_get_state(s->pipeline, &state, NULL, 0);
        if (state != previous && (state == GST_STATE_PAUSED || state == GST_STATE_PLAYING)) {
            woxLinuxAudioOnState(s->session_id, state == GST_STATE_PLAYING ? WOX_LINUX_AUDIO_PLAYING : WOX_LINUX_AUDIO_PAUSED, NULL);
            previous = state;
        }
    }
    return NULL;
}

// A clock-synchronised sink keeps the latest frame, including preroll while
// paused. The graph is constant and never includes the user-supplied filename.
static GstElement *attach_video_sink(GstElement *pipeline) {
    if (!g_gst.gst_parse_bin_from_description || !g_gst.gst_bin_get_by_name ||
        !g_gst.gst_sample_get_caps || !g_gst.gst_sample_get_buffer || !g_gst.gst_caps_get_structure ||
        !g_gst.gst_structure_get_int || !g_gst.gst_buffer_extract || !g_gst.gst_buffer_get_size ||
        !g_gst.g_object_get) return NULL;
    GError *error = NULL;
    GstElement *bin = g_gst.gst_parse_bin_from_description(
        "videoconvert ! videoscale ! video/x-raw,format=RGBA,width=(int)[1,1024],height=(int)[1,1024],pixel-aspect-ratio=1/1 ! fakesink name=frames sync=true enable-last-sample=true",
        1, &error);
    if (error || !bin) {
        if (error && g_gst.g_error_free) g_gst.g_error_free(error);
        if (bin) g_gst.gst_object_unref(bin);
        return NULL;
    }
    GstElement *sink = g_gst.gst_bin_get_by_name(bin, "frames");
    if (sink) g_gst.g_object_set(pipeline, "video-sink", bin, NULL);
    else g_gst.gst_object_unref(bin);
    return sink;
}

void *wox_linux_media_start(uint64_t session_id, const char *source, float volume, int loop, int spectrum_bands, int paused, int video, char *err_buf, int err_len) {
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

    if (video) s->frames = attach_video_sink(pipeline);
    // An audio file can contain album art or a video track. Never let
    // playbin create a second, unmanaged window for a local audio preview.
    if (paused && !video) g_gst.g_object_set(pipeline, "flags", (guint)((1 << 1) | (1 << 4)), NULL);
    if ((video && !s->frames) || !s->bus ||
        !g_gst.gst_element_set_state(pipeline, paused ? GST_STATE_PAUSED : GST_STATE_PLAYING) ||
        pthread_create(&s->thread, NULL, poll_bus, s) != 0) {
        g_gst.gst_element_set_state(pipeline, GST_STATE_NULL);
        if (s->frames) g_gst.gst_object_unref(s->frames);
        if (s->bus) g_gst.gst_object_unref(s->bus);
        g_gst.gst_object_unref(pipeline);
        free(s);
        if (err_buf && err_len > 0) snprintf(err_buf, (size_t)err_len, "GStreamer playback unavailable");
        return NULL;
    }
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
    if (s->last_sample) g_gst.gst_mini_object_unref(s->last_sample);
    if (s->frames) g_gst.gst_object_unref(s->frames);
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

int wox_media_seek(void *handle, double seconds) {
    WoxLinuxMediaSession *s = handle;
    return g_gst.gst_element_seek_simple &&
        g_gst.gst_element_seek_simple(s->pipeline, GST_FORMAT_TIME, GST_SEEK_FLAG_FLUSH, (gint64)(seconds * 1e9));
}

// A retained sample prevents reuse of the same pointer by the buffer pool.
uint8_t *wox_media_frame(void *handle, int *width, int *height) {
    WoxLinuxMediaSession *s = handle;
    if (!s->frames) return NULL;
    gpointer sample = NULL;
    g_gst.g_object_get(s->frames, "last-sample", &sample, NULL);
    if (!sample) return NULL;
    if (sample == s->last_sample) {
        g_gst.gst_mini_object_unref(sample);
        return NULL;
    }
    if (s->last_sample) g_gst.gst_mini_object_unref(s->last_sample);
    s->last_sample = sample;
    gpointer caps = g_gst.gst_sample_get_caps(sample);
    gpointer buffer = g_gst.gst_sample_get_buffer(sample);
    if (!caps || !buffer) return NULL;
    gpointer format = g_gst.gst_caps_get_structure(caps, 0);
    if (!format || !g_gst.gst_structure_get_int(format, "width", width) ||
        !g_gst.gst_structure_get_int(format, "height", height) ||
        *width <= 0 || *height <= 0 || *width > 1024 || *height > 1024) return NULL;
    size_t size = *width * *height * 4;
    if (g_gst.gst_buffer_get_size(buffer) != size) return NULL;
    uint8_t *out = malloc(size);
    if (!out || g_gst.gst_buffer_extract(buffer, 0, out, size) != size) {
        free(out);
        return NULL;
    }
    return out;
}
