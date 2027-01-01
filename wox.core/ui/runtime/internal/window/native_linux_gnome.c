//go:build linux

#include "native_linux_desktop.h"

#ifdef GDK_WINDOWING_WAYLAND
#include <gdk/gdkwayland.h>
#endif

extern int32_t woxGoLinuxPreserveMoveFocus(int32_t wayland);

#ifdef GDK_WINDOWING_WAYLAND
// Mutter can restore the old monitor-sized allocation after SetBounds has
// already requested a smaller window. Reapply the latest logical size once
// GTK acknowledges the fullscreen exit.
static gboolean restore_window_size(GtkWidget *widget, GdkFrameClock *clock, gpointer data) {
  (void)clock;
  (void)data;
  int width, height;
  gtk_window_get_default_size(GTK_WINDOW(widget), &width, &height);
  GdkWindow *surface = gtk_widget_get_window(widget);
  if (surface != NULL && !(gdk_window_get_state(surface) & GDK_WINDOW_STATE_FULLSCREEN) && width > 0 && height > 0) {
    gtk_window_resize(GTK_WINDOW(widget), width, height);
    gdk_window_resize(surface, width, height);
  }
  return G_SOURCE_REMOVE;
}

// Wait until GTK has processed the configure paired with this state change.
static gboolean on_fullscreen_changed(GtkWidget *widget, GdkEventWindowState *event, gpointer data) {
  (void)data;
  if ((event->changed_mask & GDK_WINDOW_STATE_FULLSCREEN) && !(event->new_window_state & GDK_WINDOW_STATE_FULLSCREEN)) {
    gtk_widget_add_tick_callback(widget, restore_window_size, NULL, NULL);
  }
  return FALSE;
}
#endif

// Mutter places ordinary toplevels below the Shell panel even at monitor size.
// Match Portal and GTK in logical coordinates before the first map, regardless
// of the pointer output or the pixel scale of the captured image.
bool wox_linux_desktop_fullscreen(GtkWidget *widget, const GdkRectangle *bounds) {
#ifdef GDK_WINDOWING_WAYLAND
  GdkDisplay *display = gtk_widget_get_display(widget);
  if (!GDK_IS_WAYLAND_DISPLAY(display)) {
    return false;
  }
  for (int i = 0; i < gdk_display_get_n_monitors(display); i++) {
    GdkRectangle geometry;
    gdk_monitor_get_geometry(gdk_display_get_monitor(display, i), &geometry);
    if (!gdk_rectangle_equal(&geometry, bounds)) {
      continue;
    }
    if (!g_signal_handler_find(widget, G_SIGNAL_MATCH_FUNC, 0, 0, NULL, G_CALLBACK(on_fullscreen_changed), NULL)) {
      g_signal_connect_after(widget, "window-state-event", G_CALLBACK(on_fullscreen_changed), NULL);
    }
    gtk_window_fullscreen_on_monitor(GTK_WINDOW(widget), gtk_widget_get_screen(widget), i);
    return true;
  }
#else
  (void)widget;
  (void)bounds;
#endif
  return false;
}

static const char move_key[] = "wox-move-focus";

// Mutter takes keyboard focus without deactivating the moving xdg_toplevel.
// GTK may first repeat focus-in, so only a return after focus-out ends the grab.
typedef enum { MOVE_IDLE, MOVE_REQUESTED, MOVE_BLUR_DEFERRED } MovePhase;

typedef struct {
  MovePhase phase;
  WoxLinuxBlurCallback on_blur;
  gpointer data;
} MoveFocus;

// Observe the grab before GTK dispatches each event to the normal window handlers.
static gboolean on_move_event(GtkWidget *widget, GdkEvent *event, gpointer data) {
  (void)widget;
  MoveFocus *move = data;
  if (move->phase == MOVE_IDLE) {
    return FALSE;
  }
  if (event->type == GDK_WINDOW_STATE && move->phase == MOVE_BLUR_DEFERRED &&
      (event->window_state.changed_mask & GDK_WINDOW_STATE_FOCUSED) &&
      !(event->window_state.new_window_state & GDK_WINDOW_STATE_FOCUSED)) {
    // A different window was activated without a keyboard re-entry.
    move->phase = MOVE_IDLE;
    move->on_blur(move->data);
  } else if (event->type == GDK_UNMAP ||
             (event->type == GDK_FOCUS_CHANGE && event->focus_change.in && move->phase == MOVE_BLUR_DEFERRED) ||
             (event->type == GDK_BUTTON_RELEASE && event->button.button == GDK_BUTTON_PRIMARY)) {
    // A rejected move delivers the button release to the client.
    move->phase = MOVE_IDLE;
  }
  return FALSE;
}

// Only track a real Wayland toplevel on a desktop that grabs the keyboard during moves.
void wox_linux_desktop_begin_move(GtkWidget *widget, WoxLinuxBlurCallback on_blur, gpointer data) {
  bool wayland = false;
#ifdef GDK_WINDOWING_WAYLAND
  wayland = GDK_IS_WAYLAND_DISPLAY(gtk_widget_get_display(widget));
#endif
  if (!woxGoLinuxPreserveMoveFocus(wayland)) {
    return;
  }
  MoveFocus *move = g_object_get_data(G_OBJECT(widget), move_key);
  if (move == NULL) {
    move = g_new0(MoveFocus, 1);
    g_object_set_data_full(G_OBJECT(widget), move_key, move, g_free);
    g_signal_connect(widget, "event", G_CALLBACK(on_move_event), move);
  }
  *move = (MoveFocus){.phase = MOVE_REQUESTED, .on_blur = on_blur, .data = data};
}

// A deactivated toplevel has genuinely lost focus even if a move was requested.
static bool defer_move_blur(MoveFocus *move, bool activated) {
  if (move == NULL || move->phase == MOVE_IDLE) {
    return false;
  }
  move->phase = activated ? MOVE_BLUR_DEFERRED : MOVE_IDLE;
  return activated;
}

bool wox_linux_desktop_defer_move_blur(GtkWidget *widget) {
  MoveFocus *move = g_object_get_data(G_OBJECT(widget), move_key);
  GdkWindow *surface = gtk_widget_get_window(widget);
  return defer_move_blur(move, surface != NULL && (gdk_window_get_state(surface) & GDK_WINDOW_STATE_FOCUSED));
}
