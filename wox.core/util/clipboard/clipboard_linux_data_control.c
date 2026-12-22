//go:build linux

#include "clipboard_linux_data_control.h"

#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <wayland-client.h>

#include "clipboard_ext_data_control_v1_client_protocol.h"

#define WOX_DATA_CONTROL_MAX_BYTES (64U * 1024U * 1024U)
#define WOX_DATA_CONTROL_READ_TIMEOUT_MS 2000

typedef struct WoxDataControlOffer {
    struct ext_data_control_offer_v1 *offer;
    char **mime_types;
    size_t mime_count;
    struct WoxDataControlOffer *next;
} WoxDataControlOffer;

// Transfer descriptors are passed to Go so blocked readers cannot stall Wayland dispatch indefinitely.
typedef struct WoxDataControlTransfer {
    int fd;
    struct WoxDataControlTransfer *next;
} WoxDataControlTransfer;

typedef struct WoxDataControlState {
    struct wl_display *display;
    struct wl_registry *registry;
    struct wl_seat *seat;
    struct ext_data_control_manager_v1 *manager;
    struct ext_data_control_device_v1 *device;
    struct ext_data_control_source_v1 *source;
    WoxDataControlTransfer *transfers;
    WoxDataControlOffer *offers;
    WoxDataControlOffer *selection;
    int finished;
    unsigned int selection_events;
} WoxDataControlState;

static void wox_data_control_set_error(WoxDataControlReadResult *result, const char *format, ...) {
    va_list args;
    va_start(args, format);
    if (vasprintf(&result->error, format, args) < 0) {
        result->error = NULL;
    }
    va_end(args);
}

static WoxDataControlOffer *wox_data_control_find_offer(
    WoxDataControlState *state,
    struct ext_data_control_offer_v1 *offer) {
    for (WoxDataControlOffer *item = state->offers; item != NULL; item = item->next) {
        if (item->offer == offer) {
            return item;
        }
    }
    return NULL;
}

static void wox_data_control_offer_mime(
    void *data,
    struct ext_data_control_offer_v1 *offer,
    const char *mime_type) {
    (void)offer;
    WoxDataControlOffer *item = data;
    char **mime_types = realloc(item->mime_types, (item->mime_count + 1) * sizeof(char *));
    if (mime_types == NULL) {
        return;
    }
    item->mime_types = mime_types;
    item->mime_types[item->mime_count] = strdup(mime_type);
    if (item->mime_types[item->mime_count] != NULL) {
        item->mime_count++;
    }
}

static const struct ext_data_control_offer_v1_listener wox_data_control_offer_listener = {
    .offer = wox_data_control_offer_mime,
};

static void wox_data_control_device_offer(
    void *data,
    struct ext_data_control_device_v1 *device,
    struct ext_data_control_offer_v1 *offer) {
    (void)device;
    WoxDataControlState *state = data;
    WoxDataControlOffer *item = calloc(1, sizeof(WoxDataControlOffer));
    if (item == NULL) {
        ext_data_control_offer_v1_destroy(offer);
        return;
    }
    item->offer = offer;
    item->next = state->offers;
    state->offers = item;
    ext_data_control_offer_v1_add_listener(offer, &wox_data_control_offer_listener, item);
}

static void wox_data_control_device_selection(
    void *data,
    struct ext_data_control_device_v1 *device,
    struct ext_data_control_offer_v1 *offer) {
    (void)device;
    WoxDataControlState *state = data;
    state->selection = offer == NULL ? NULL : wox_data_control_find_offer(state, offer);
    state->selection_events++;
}

static void wox_data_control_device_finished(
    void *data,
    struct ext_data_control_device_v1 *device) {
    (void)device;
    WoxDataControlState *state = data;
    state->finished = 1;
}

static void wox_data_control_device_primary_selection(
    void *data,
    struct ext_data_control_device_v1 *device,
    struct ext_data_control_offer_v1 *offer) {
    (void)data;
    (void)device;
    (void)offer;
}

static const struct ext_data_control_device_v1_listener wox_data_control_device_listener = {
    .data_offer = wox_data_control_device_offer,
    .selection = wox_data_control_device_selection,
    .finished = wox_data_control_device_finished,
    .primary_selection = wox_data_control_device_primary_selection,
};

static void wox_data_control_registry_global(
    void *data,
    struct wl_registry *registry,
    uint32_t name,
    const char *interface,
    uint32_t version) {
    WoxDataControlState *state = data;
    if (strcmp(interface, ext_data_control_manager_v1_interface.name) == 0) {
        state->manager = wl_registry_bind(
            registry,
            name,
            &ext_data_control_manager_v1_interface,
            version < 1 ? version : 1);
        return;
    }
    if (state->seat == NULL && strcmp(interface, wl_seat_interface.name) == 0) {
        uint32_t seat_version = version < 5 ? version : 5;
        state->seat = wl_registry_bind(registry, name, &wl_seat_interface, seat_version);
    }
}

static void wox_data_control_registry_global_remove(
    void *data,
    struct wl_registry *registry,
    uint32_t name) {
    (void)data;
    (void)registry;
    (void)name;
}

static const struct wl_registry_listener wox_data_control_registry_listener = {
    .global = wox_data_control_registry_global,
    .global_remove = wox_data_control_registry_global_remove,
};

static int wox_data_control_offer_is_sensitive(const WoxDataControlOffer *offer) {
    if (offer == NULL) {
        return 0;
    }
    for (size_t i = 0; i < offer->mime_count; i++) {
        if (strcasecmp(offer->mime_types[i], "x-kde-passwordManagerHint") == 0) {
            return 1;
        }
    }
    return 0;
}

static const char *wox_data_control_choose_mime(const WoxDataControlOffer *offer) {
    static const char *preferred[] = {
        "text/uri-list",
        "image/png",
        "text/plain;charset=utf-8",
        "text/plain",
        "UTF8_STRING",
    };
    for (size_t candidate = 0; candidate < sizeof(preferred) / sizeof(preferred[0]); candidate++) {
        for (size_t i = 0; i < offer->mime_count; i++) {
            if (strcasecmp(offer->mime_types[i], preferred[candidate]) == 0) {
                return offer->mime_types[i];
            }
        }
    }
    return NULL;
}

static int wox_data_control_append(
    WoxDataControlReadResult *result,
    const uint8_t *data,
    size_t size) {
    if (size > WOX_DATA_CONTROL_MAX_BYTES - result->size) {
        wox_data_control_set_error(result, "clipboard payload exceeds %u bytes", WOX_DATA_CONTROL_MAX_BYTES);
        return -1;
    }
    uint8_t *buffer = realloc(result->data, result->size + size);
    if (buffer == NULL && size > 0) {
        wox_data_control_set_error(result, "failed to allocate clipboard payload buffer");
        return -1;
    }
    result->data = buffer;
    memcpy(result->data + result->size, data, size);
    result->size += size;
    return 0;
}

static int wox_data_control_receive(
    WoxDataControlState *state,
    const char *mime_type,
    WoxDataControlReadResult *result) {
    int pipe_fds[2];
    if (pipe2(pipe_fds, O_CLOEXEC) != 0) {
        wox_data_control_set_error(result, "failed to create clipboard transfer pipe: %s", strerror(errno));
        return -1;
    }

    ext_data_control_offer_v1_receive(state->selection->offer, mime_type, pipe_fds[1]);
    close(pipe_fds[1]);
    if (wl_display_flush(state->display) < 0 && errno != EAGAIN) {
        wox_data_control_set_error(result, "failed to flush clipboard receive request: %s", strerror(errno));
        close(pipe_fds[0]);
        return -1;
    }

    int flags = fcntl(pipe_fds[0], F_GETFL, 0);
    if (flags >= 0) {
        (void)fcntl(pipe_fds[0], F_SETFL, flags | O_NONBLOCK);
    }

    uint8_t buffer[16384];
    for (;;) {
        struct pollfd poll_fd = {
            .fd = pipe_fds[0],
            .events = POLLIN | POLLHUP,
        };
        int poll_result = poll(&poll_fd, 1, WOX_DATA_CONTROL_READ_TIMEOUT_MS);
        if (poll_result == 0) {
            wox_data_control_set_error(result, "timed out reading clipboard data");
            close(pipe_fds[0]);
            return -1;
        }
        if (poll_result < 0) {
            if (errno == EINTR) {
                continue;
            }
            wox_data_control_set_error(result, "failed waiting for clipboard data: %s", strerror(errno));
            close(pipe_fds[0]);
            return -1;
        }

        ssize_t read_size = read(pipe_fds[0], buffer, sizeof(buffer));
        if (read_size > 0) {
            if (wox_data_control_append(result, buffer, (size_t)read_size) != 0) {
                close(pipe_fds[0]);
                return -1;
            }
            continue;
        }
        if (read_size == 0) {
            break;
        }
        if (errno == EAGAIN || errno == EWOULDBLOCK || errno == EINTR) {
            continue;
        }
        wox_data_control_set_error(result, "failed reading clipboard data: %s", strerror(errno));
        close(pipe_fds[0]);
        return -1;
    }

    close(pipe_fds[0]);
    return 0;
}

static void wox_data_control_state_destroy(WoxDataControlState *state) {
    while (state->transfers != NULL) {
        WoxDataControlTransfer *transfer = state->transfers;
        state->transfers = transfer->next;
        close(transfer->fd);
        free(transfer);
    }
    if (state->source != NULL) {
        ext_data_control_source_v1_destroy(state->source);
    }
    WoxDataControlOffer *offer = state->offers;
    while (offer != NULL) {
        WoxDataControlOffer *next = offer->next;
        if (offer->offer != NULL) {
            ext_data_control_offer_v1_destroy(offer->offer);
        }
        for (size_t i = 0; i < offer->mime_count; i++) {
            free(offer->mime_types[i]);
        }
        free(offer->mime_types);
        free(offer);
        offer = next;
    }
    if (state->device != NULL) {
        ext_data_control_device_v1_destroy(state->device);
    }
    if (state->manager != NULL) {
        ext_data_control_manager_v1_destroy(state->manager);
    }
    if (state->seat != NULL) {
        wl_seat_destroy(state->seat);
    }
    if (state->registry != NULL) {
        wl_registry_destroy(state->registry);
    }
    if (state->display != NULL) {
        wl_display_disconnect(state->display);
    }
}

// wox_data_control_connect_selection opens a short-lived Wayland connection and
// populates state->selection via ext-data-control-v1. Returns 0 on success.
static int wox_data_control_connect_selection(WoxDataControlState *state, WoxDataControlReadResult *result) {
    state->display = wl_display_connect(NULL);
    if (state->display == NULL) {
        wox_data_control_set_error(result, "failed to connect to the Wayland display");
        return -1;
    }
    state->registry = wl_display_get_registry(state->display);
    wl_registry_add_listener(state->registry, &wox_data_control_registry_listener, state);
    if (wl_display_roundtrip(state->display) < 0) {
        wox_data_control_set_error(result, "failed to enumerate Wayland globals");
        return -1;
    }
    if (state->manager == NULL) {
        wox_data_control_set_error(result, "ext-data-control-v1 is not available");
        return -1;
    }
    if (state->seat == NULL) {
        wox_data_control_set_error(result, "Wayland seat is not available");
        return -1;
    }

    state->device = ext_data_control_manager_v1_get_data_device(state->manager, state->seat);
    ext_data_control_device_v1_add_listener(state->device, &wox_data_control_device_listener, state);
    if (wl_display_roundtrip(state->display) < 0 || state->finished) {
        wox_data_control_set_error(result, "failed to initialize ext-data-control-v1 clipboard access");
        return -1;
    }
    return 0;
}

int wox_data_control_is_sensitive(WoxDataControlReadResult *result) {
    memset(result, 0, sizeof(*result));
    WoxDataControlState state = {0};

    if (wox_data_control_connect_selection(&state, result) != 0) {
        wox_data_control_state_destroy(&state);
        return -1;
    }
    int sensitive = (state.selection != NULL && wox_data_control_offer_is_sensitive(state.selection)) ? 1 : 0;
    result->sensitive = sensitive;
    wox_data_control_state_destroy(&state);
    return sensitive;
}

int wox_data_control_read(WoxDataControlReadResult *result, int skip_sensitive) {
    memset(result, 0, sizeof(*result));
    WoxDataControlState state = {0};

    if (wox_data_control_connect_selection(&state, result) != 0) {
        wox_data_control_state_destroy(&state);
        return -1;
    }
    if (state.selection == NULL) {
        wox_data_control_state_destroy(&state);
        return 1;
    }

    result->sensitive = wox_data_control_offer_is_sensitive(state.selection);
    if (skip_sensitive && result->sensitive) {
        wox_data_control_state_destroy(&state);
        return 0;
    }

    const char *mime_type = wox_data_control_choose_mime(state.selection);
    if (mime_type == NULL) {
        wox_data_control_state_destroy(&state);
        return 1;
    }
    result->mime_type = strdup(mime_type);
    if (result->mime_type == NULL) {
        wox_data_control_set_error(result, "failed to allocate clipboard MIME type");
        wox_data_control_state_destroy(&state);
        return -1;
    }

    int receive_result = wox_data_control_receive(&state, mime_type, result);
    wox_data_control_state_destroy(&state);
    if (receive_result != 0) {
        return -1;
    }
    return 0;
}

// A separate connection observes ownership events, including copies of identical data.
WoxDataControlState *wox_data_control_watch_start(WoxDataControlReadResult *result) {
    memset(result, 0, sizeof(*result));
    WoxDataControlState *state = calloc(1, sizeof(*state));
    if (state == NULL) return NULL;
    state->display = wl_display_connect(NULL);
    if (state->display == NULL) goto fail;
    state->registry = wl_display_get_registry(state->display);
    wl_registry_add_listener(state->registry, &wox_data_control_registry_listener, state);
    if (wl_display_roundtrip(state->display) < 0 || state->manager == NULL || state->seat == NULL) goto fail;
    state->device = ext_data_control_manager_v1_get_data_device(state->manager, state->seat);
    ext_data_control_device_v1_add_listener(state->device, &wox_data_control_device_listener, state);
    if (wl_display_roundtrip(state->display) < 0 || state->finished) goto fail;
    state->selection_events = 0;
    return state;
fail:
    wox_data_control_set_error(result, "failed to start Wayland clipboard observer");
    wox_data_control_state_destroy(state);
    free(state);
    return NULL;
}

int wox_data_control_watch_next(WoxDataControlState *state, WoxDataControlReadResult *result) {
    struct pollfd fd = {.fd = wl_display_get_fd(state->display), .events = POLLIN};
    while (state->selection_events == 0 && !state->finished) {
        if (wl_display_dispatch_pending(state->display) < 0) return -1;
        if (state->selection_events != 0) break;
        int ready = poll(&fd, 1, 1500);
        if (ready <= 0 || wl_display_dispatch(state->display) < 0) return -1;
    }
    if (state->selection == NULL) return 1;
    const char *mime = wox_data_control_choose_mime(state->selection);
    if (mime == NULL) return 1;
    result->mime_type = strdup(mime);
    if (result->mime_type == NULL) return -1;
    return wox_data_control_receive(state, mime, result);
}

void wox_data_control_watch_close(WoxDataControlState *state) {
    if (state == NULL) return;
    wox_data_control_state_destroy(state);
    free(state);
}

// Keep sends in the owning connection; Go retains the immutable payload and writes each descriptor with a deadline.
static void wox_data_control_source_send(
    void *data,
    struct ext_data_control_source_v1 *source,
    const char *mime_type,
    int32_t fd) {
    (void)source;
    (void)mime_type;
    WoxDataControlState *state = data;
    WoxDataControlTransfer *transfer = calloc(1, sizeof(*transfer));
    int flags = fcntl(fd, F_GETFL, 0);
    if (transfer == NULL || flags < 0 || fcntl(fd, F_SETFL, flags | O_NONBLOCK) < 0) {
        free(transfer);
        close(fd);
        return;
    }
    transfer->fd = fd;
    transfer->next = state->transfers;
    state->transfers = transfer;
}

static void wox_data_control_source_cancelled(void *data, struct ext_data_control_source_v1 *source) {
    (void)source;
    WoxDataControlState *state = data;
    state->finished = 1;
}

static const struct ext_data_control_source_v1_listener wox_data_control_source_listener = {
    .send = wox_data_control_source_send,
    .cancelled = wox_data_control_source_cancelled,
};

// Data-control publishes in the background without requiring focus, wl-copy, or a RemoteDesktop session.
WoxDataControlState *wox_data_control_write_start(const char *mime_type, WoxDataControlReadResult *result) {
    WoxDataControlState *state = wox_data_control_watch_start(result);
    if (state == NULL) return NULL;
    state->source = ext_data_control_manager_v1_create_data_source(state->manager);
    if (state->source == NULL) goto fail;
    ext_data_control_source_v1_add_listener(state->source, &wox_data_control_source_listener, state);
    ext_data_control_source_v1_offer(state->source, mime_type);
    if (strcmp(mime_type, "text/plain;charset=utf-8") == 0) {
        ext_data_control_source_v1_offer(state->source, "text/plain");
    }
    ext_data_control_device_v1_set_selection(state->device, state->source);
    if (wl_display_roundtrip(state->display) < 0) goto fail;
    return state;
fail:
    wox_data_control_set_error(result, "failed to publish Wayland clipboard selection");
    wox_data_control_watch_close(state);
    return NULL;
}

// Sleep in Wayland dispatch until a reader requests bytes or another owner replaces this source.
int wox_data_control_write_next(WoxDataControlState *state) {
    while (state->transfers == NULL) {
        if (state->finished || wl_display_dispatch(state->display) < 0) return -1;
    }
    WoxDataControlTransfer *transfer = state->transfers;
    state->transfers = transfer->next;
    int fd = transfer->fd;
    free(transfer);
    return fd;
}

void wox_data_control_read_result_free(WoxDataControlReadResult *result) {
    if (result == NULL) {
        return;
    }
    free(result->mime_type);
    free(result->data);
    free(result->error);
    memset(result, 0, sizeof(*result));
}
