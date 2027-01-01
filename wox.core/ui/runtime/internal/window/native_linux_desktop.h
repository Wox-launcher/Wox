#ifndef WOX_UI_NATIVE_LINUX_DESKTOP_H
#define WOX_UI_NATIVE_LINUX_DESKTOP_H

#include <gtk/gtk.h>
#include <stdbool.h>

// Desktop adapters borrow GTK widgets on the owning thread. Any retained focus
// state belongs to the adapter and is released with the widget, not WoxLinuxWindow.
bool wox_linux_desktop_init_threads(void);
bool wox_linux_desktop_supports_corner_shape(GtkWidget *widget);
void wox_linux_desktop_remember_focus(GtkWidget *widget);
bool wox_linux_desktop_can_restore_focus(GtkWidget *widget);
void wox_linux_desktop_restore_focus(GtkWidget *widget);
typedef void (*WoxLinuxBlurCallback)(gpointer data);
void wox_linux_desktop_begin_move(GtkWidget *widget, WoxLinuxBlurCallback on_blur, gpointer data);
bool wox_linux_desktop_defer_move_blur(GtkWidget *widget);
void wox_linux_desktop_clear_focus(GtkWidget *widget);
void wox_linux_desktop_skip_taskbar(GtkWidget *widget);
void wox_linux_desktop_activate(GtkWidget *widget);
bool wox_linux_desktop_fullscreen(GtkWidget *widget, const GdkRectangle *bounds);
void wox_linux_desktop_resize(GtkWidget *widget, int width, int height);
bool wox_linux_desktop_get_position(GtkWidget *widget, int *x, int *y);
bool wox_linux_desktop_accessory_needs_resize(GtkWidget *widget, int inset, int height, int *x, int *content_y);
unsigned long wox_linux_desktop_window_id(GtkWidget *widget);
int wox_linux_desktop_compositor_present(GtkWidget *widget);
bool wox_linux_desktop_uses_single_overlay_surface(GtkWidget *widget);
GtkWidget *wox_linux_desktop_create_webview_host(void);
void wox_linux_desktop_shape_webview_host(GtkWidget *host, cairo_region_t *region, GdkRectangle occlusion);

#endif
