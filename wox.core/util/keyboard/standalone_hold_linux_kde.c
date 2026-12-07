//go:build linux && cgo

#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <stdlib.h>
#include <unistd.h>

struct libevdev;
struct libevdev_uinput;

struct wox_kde_relay {
    void *library;
    struct libevdev_uinput *device;
    void (*destroy)(struct libevdev_uinput *);
    int fd;
};

// Clone the keyboard's capabilities without adding a link-time dependency to Wox.
static int create_relay_device(struct wox_kde_relay *relay, int source, const char *name) {
    int (*new_from_fd)(int, struct libevdev **);
    void (*free_device)(struct libevdev *);
    void (*set_name)(struct libevdev *, const char *);
    int (*create)(const struct libevdev *, int, struct libevdev_uinput **);

    new_from_fd = dlsym(relay->library, "libevdev_new_from_fd");
    free_device = dlsym(relay->library, "libevdev_free");
    set_name = dlsym(relay->library, "libevdev_set_name");
    create = dlsym(relay->library, "libevdev_uinput_create_from_device");
    relay->destroy = dlsym(relay->library, "libevdev_uinput_destroy");
    if (!new_from_fd || !free_device || !set_name || !create || !relay->destroy) {
        return -ENOSYS;
    }

    struct libevdev *original;
    int result = new_from_fd(source, &original);
    if (result < 0) {
        return result;
    }
    set_name(original, name);
    result = create(original, relay->fd, &relay->device);
    free_device(original);
    return result;
}

int wox_kde_relay_open(int source, const char *name, struct wox_kde_relay **out) {
    struct wox_kde_relay *relay = calloc(1, sizeof(*relay));
    if (!relay) {
        return -ENOMEM;
    }
    relay->fd = open("/dev/uinput", O_RDWR | O_NONBLOCK | O_CLOEXEC);
    if (relay->fd < 0) {
        int result = -errno;
        free(relay);
        return result;
    }
    relay->library = dlopen("libevdev.so.2", RTLD_NOW | RTLD_LOCAL);
    int result = relay->library ? create_relay_device(relay, source, name) : -ENOSYS;
    if (result < 0) {
        if (relay->library) {
            dlclose(relay->library);
        }
        close(relay->fd);
        free(relay);
        return result;
    }
    *out = relay;
    return relay->fd;
}

void wox_kde_relay_close(struct wox_kde_relay *relay) {
    relay->destroy(relay->device);
    close(relay->fd);
    dlclose(relay->library);
    free(relay);
}
