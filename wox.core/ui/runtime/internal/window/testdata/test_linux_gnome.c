#include <assert.h>
#include "../native_linux_gnome.c"

// Exercise GTK event order without opening a display or registering global shortcuts.
int32_t woxGoLinuxPreserveMoveFocus(int32_t wayland) {
  return wayland;
}

static void count_blur(gpointer data) {
  (*(int *)data)++;
}

// GTK reports the same size for a displaced toplevel. Require the compositor's
// fullscreen acknowledgement as well as the selected output and logical size.
static void await_geometry(GtkWidget *widget, GdkMonitor *monitor, bool fullscreen, int width, int height) {
  gint64 deadline = g_get_monotonic_time() + 3 * G_TIME_SPAN_SECOND;
  while (g_get_monotonic_time() < deadline) {
    g_main_context_iteration(NULL, FALSE);
    GdkWindow *window = gtk_widget_get_window(widget);
    if (window != NULL && ((gdk_window_get_state(window) & GDK_WINDOW_STATE_FULLSCREEN) != 0) == fullscreen &&
        gdk_window_get_width(window) == width && gdk_window_get_height(window) == height &&
        gdk_display_get_monitor_at_window(gtk_widget_get_display(widget), window) == monitor) {
      return;
    }
    g_usleep(1000);
  }
  assert(false && "timed out waiting for the requested monitor, fullscreen state and size");
}

// Run explicitly on GNOME Wayland with WOX_LIVE_GNOME_FULLSCREEN=1.
static void test_live_fullscreen(void) {
  gtk_init(NULL, NULL);
  GdkDisplay *display = gdk_display_get_default();
  for (int i = 0; i < gdk_display_get_n_monitors(display); i++) {
    GdkMonitor *monitor = gdk_display_get_monitor(display, i);
    GdkRectangle bounds;
    gdk_monitor_get_geometry(monitor, &bounds);
    GtkWidget *widget = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    GtkWindow *window = GTK_WINDOW(widget);
    gtk_window_set_decorated(window, FALSE);
    gtk_window_set_resizable(window, FALSE);
    GdkRectangle partial = bounds;
    partial.height--;
    assert(!wox_linux_desktop_fullscreen(widget, &partial));
    assert(wox_linux_desktop_fullscreen(widget, &bounds));
    gtk_window_set_default_size(window, bounds.width, bounds.height);
    gtk_widget_set_size_request(widget, bounds.width, bounds.height);
    gtk_widget_show(widget);
    await_geometry(widget, monitor, true, bounds.width, bounds.height);

    gtk_window_unfullscreen(window);
    gtk_window_set_default_size(window, 480, 60);
    gtk_widget_set_size_request(widget, 480, 60);
    gtk_window_resize(window, 480, 60);
    await_geometry(widget, monitor, false, 480, 60);
    gtk_widget_destroy(widget);
  }
}

int main(void) {
  if (g_strcmp0(g_getenv("WOX_LIVE_GNOME_FULLSCREEN"), "1") == 0) {
    test_live_fullscreen();
  }
  int blurs = 0;
  MoveFocus move = {.phase = MOVE_REQUESTED, .on_blur = count_blur, .data = &blurs};
  GdkEvent enter = {.focus_change = {.type = GDK_FOCUS_CHANGE, .in = TRUE}};
  GdkEvent deactivate = {.window_state = {.type = GDK_WINDOW_STATE, .changed_mask = GDK_WINDOW_STATE_FOCUSED}};
  GdkEvent release = {.button = {.type = GDK_BUTTON_RELEASE, .button = GDK_BUTTON_PRIMARY}};
  GdkEvent unmap = {.type = GDK_UNMAP};

  // GTK repeats focus-in at grab start. Only the second one ends the move.
  on_move_event(NULL, &enter, &move);
  assert(defer_move_blur(&move, true));
  on_move_event(NULL, &enter, &move);
  assert(!defer_move_blur(&move, true));
  assert(blurs == 0);

  // A real deactivation during the grab must reach the normal handler exactly once.
  move.phase = MOVE_REQUESTED;
  assert(defer_move_blur(&move, true));
  on_move_event(NULL, &deactivate, &move);
  on_move_event(NULL, &deactivate, &move);
  assert(blurs == 1);

  move.phase = MOVE_REQUESTED;
  assert(!defer_move_blur(&move, false));
  move.phase = MOVE_REQUESTED;
  on_move_event(NULL, &release, &move);
  assert(!defer_move_blur(&move, true));
  move.phase = MOVE_REQUESTED;
  assert(defer_move_blur(&move, true));
  on_move_event(NULL, &unmap, &move);
  assert(!defer_move_blur(&move, true));
  assert(blurs == 1);
  return 0;
}
