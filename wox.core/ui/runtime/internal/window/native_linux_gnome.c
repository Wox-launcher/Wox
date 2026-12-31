//go:build linux

#include "native_linux_desktop.h"

#ifdef GDK_WINDOWING_WAYLAND
#include <gdk/gdkwayland.h>
#endif

extern int32_t woxGoLinuxPreserveMoveFocus(int32_t wayland);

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
