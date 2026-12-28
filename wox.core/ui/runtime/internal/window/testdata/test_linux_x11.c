#include "native_linux_desktop.h"
#include <gdk/gdkx.h>
#include <X11/Xatom.h>
#include <X11/extensions/shape.h>
#include <assert.h>
#include <stdio.h>

void wox_linux_note_stage(const char *stage) {
  (void)stage;
}

// Simulate the WM's active-window property without running a desktop session.
static void set_active(Display *display, Window window) {
  Atom active = XInternAtom(display, "_NET_ACTIVE_WINDOW", False);
  XChangeProperty(display, DefaultRootWindow(display), active, XA_WINDOW, 32,
                  PropModeReplace, (unsigned char *)&window, 1);
  XSync(display, False);
}

// Read the actual EWMH message, rather than inspecting adapter implementation state.
static XClientMessageEvent expect_message(Display *display, const char *name, Window target) {
  XSync(display, False);
  XEvent event;
  assert(XCheckTypedEvent(display, ClientMessage, &event));
  assert(event.xclient.message_type == XInternAtom(display, name, False));
  assert(event.xclient.window == target);
  assert(event.xclient.format == 32);
  return event.xclient;
}

static void expect_no_message(Display *display) {
  XSync(display, False);
  XEvent event;
  assert(!XCheckTypedEvent(display, ClientMessage, &event));
}

// GTK sends its own mapping messages; isolate those from the adapter operation.
static void discard_mapping_messages(Display *display) {
  XSync(display, False);
  XEvent event;
  while (XCheckTypedEvent(display, ClientMessage, &event)) {}
}

// Check the server's actual pixel regions, including the input shape.
static void check_host_shape(GtkWidget *host, int kind, bool clipped) {
  Display *display = GDK_DISPLAY_XDISPLAY(gtk_widget_get_display(host));
  int count, ordering;
  XRectangle *rects = XShapeGetRectangles(display, wox_linux_desktop_window_id(host), kind, &count, &ordering);
  int scale = gtk_widget_get_scale_factor(host);
  cairo_region_t *actual = cairo_region_create();
  for (int i = 0; i < count; i++) {
    cairo_rectangle_int_t rect = {rects[i].x, rects[i].y, rects[i].width, rects[i].height};
    cairo_region_union_rectangle(actual, &rect);
  }
  XFree(rects);
  cairo_rectangle_int_t full = {0, 0, 360 * scale, 220 * scale};
  cairo_region_t *expected = cairo_region_create_rectangle(&full);
  if (clipped) {
    cairo_rectangle_int_t cut = {100 * scale, 50 * scale, 80 * scale, 40 * scale};
    cairo_region_subtract_rectangle(expected, &cut);
  }
  assert(cairo_region_equal(actual, expected));
  cairo_region_destroy(actual);
  cairo_region_destroy(expected);
}

// Use a real overlay child to catch scaling twice and stale shapes after close.
static void test_webview_host(void) {
  GtkWidget *window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  GtkWidget *overlay = gtk_overlay_new();
  GtkWidget *host = wox_linux_desktop_create_webview_host();
  gtk_window_set_default_size(GTK_WINDOW(window), 480, 280);
  gtk_container_add(GTK_CONTAINER(window), overlay);
  gtk_container_add(GTK_CONTAINER(overlay), gtk_drawing_area_new());
  gtk_overlay_add_overlay(GTK_OVERLAY(overlay), host);
  gtk_widget_set_margin_start(host, 50);
  gtk_widget_set_margin_top(host, 20);
  gtk_widget_set_size_request(host, 360, 220);
  gtk_widget_show(host);
  gtk_widget_show_all(window);
  for (int open = 1; open >= 0; open--) {
    GdkRectangle panel = {150, 70, open * 80, open * 40};
    cairo_rectangle_int_t full = {0, 0, 360, 220};
    cairo_region_t *region = cairo_region_create_rectangle(&full);
    wox_linux_desktop_shape_webview_host(host, region, panel);
    cairo_region_destroy(region);
    // GDK applies bounding shape changes during the next frame.
    GdkFrameClock *clock = gtk_widget_get_frame_clock(host);
    gint64 before = gdk_frame_clock_get_frame_counter(clock);
    gdk_frame_clock_request_phase(clock, GDK_FRAME_CLOCK_PHASE_PAINT);
    while (gdk_frame_clock_get_frame_counter(clock) == before) g_main_context_iteration(NULL, TRUE);
    gdk_display_sync(gtk_widget_get_display(host));
    check_host_shape(host, ShapeBounding, open);
    check_host_shape(host, ShapeInput, open);
  }
  gtk_widget_destroy(window);
}

// Exercise native focus lifetime, mapping hints, activation and resize on Xvfb.
int main(int argc, char **argv) {
  assert(wox_linux_desktop_init_threads());
  assert(gtk_init_check(&argc, &argv));
  Display *display = GDK_DISPLAY_XDISPLAY(gdk_display_get_default());
  g_setenv("XDG_SESSION_TYPE", "x11", TRUE);
  g_setenv("XDG_CURRENT_DESKTOP", "KDE", TRUE);
  GtkWidget *probe = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  assert(!wox_linux_desktop_uses_single_overlay_surface(probe));
  g_setenv("XDG_CURRENT_DESKTOP", "Deepin:DDE", TRUE);
  assert(wox_linux_desktop_uses_single_overlay_surface(probe));
  g_setenv("XDG_SESSION_TYPE", "wayland", TRUE);
  assert(!wox_linux_desktop_uses_single_overlay_surface(probe));
  gtk_widget_destroy(probe);
  test_webview_host();

  Window root = DefaultRootWindow(display);
  XSelectInput(display, root, SubstructureNotifyMask);

  GtkWidget *first = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  GtkWidget *second = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  g_object_ref_sink(first);
  g_object_ref_sink(second);
  // Unrealized widgets and non-X11 displays have no usable native window.
  assert(wox_linux_desktop_window_id(first) == None);
  assert(wox_linux_desktop_compositor_present(first) == -1);
  wox_linux_desktop_activate(first);
  wox_linux_desktop_skip_taskbar(first);
  wox_linux_desktop_resize(first, 200, 100);
  wox_linux_desktop_remember_focus(first);
  assert(!wox_linux_desktop_can_restore_focus(first));

  gtk_widget_show(first);
  gtk_widget_show(second);
  discard_mapping_messages(display);
  Window first_id = wox_linux_desktop_window_id(first);
  Window second_id = wox_linux_desktop_window_id(second);
  assert(first_id != None && second_id != None && first_id != second_id);
  Window foreign = XCreateSimpleWindow(display, root, 10, 10, 300, 200, 0, 0, 0);
  XMapWindow(display, foreign);
  set_active(display, foreign);
  wox_linux_desktop_remember_focus(first);
  assert(wox_linux_desktop_can_restore_focus(first));
  assert(!wox_linux_desktop_can_restore_focus(second));
  set_active(display, first_id);
  wox_linux_desktop_remember_focus(first);
  wox_linux_desktop_remember_focus(second);
  wox_linux_desktop_restore_focus(first);
  XClientMessageEvent activation = expect_message(display, "_NET_ACTIVE_WINDOW", foreign);
  assert(activation.data.l[0] == 2 && activation.data.l[1] == CurrentTime);
  assert(!wox_linux_desktop_can_restore_focus(first));
  assert(wox_linux_desktop_can_restore_focus(second));
  wox_linux_desktop_restore_focus(first);
  expect_no_message(display);
  wox_linux_desktop_restore_focus(second);
  expect_message(display, "_NET_ACTIVE_WINDOW", first_id);

  set_active(display, foreign);
  wox_linux_desktop_remember_focus(first);
  wox_linux_desktop_clear_focus(first);
  wox_linux_desktop_restore_focus(first);
  expect_no_message(display);
  // A closed or unmapped foreign target must never abort GTK or receive activation.
  wox_linux_desktop_remember_focus(first);
  XUnmapWindow(display, foreign);
  wox_linux_desktop_restore_focus(first);
  expect_no_message(display);
  XMapWindow(display, foreign);
  wox_linux_desktop_remember_focus(first);
  XDestroyWindow(display, foreign);
  wox_linux_desktop_restore_focus(first);
  expect_no_message(display);
  wox_linux_desktop_remember_focus(first);
  assert(!wox_linux_desktop_can_restore_focus(first));

  wox_linux_desktop_activate(first);
  activation = expect_message(display, "_NET_ACTIVE_WINDOW", first_id);
  assert(activation.data.l[0] == 2);
  for (int remap = 0; remap < 2; remap++) {
    gtk_widget_hide(first);
    gtk_widget_show(first);
    discard_mapping_messages(display);
    wox_linux_desktop_skip_taskbar(first);
    XClientMessageEvent state = expect_message(display, "_NET_WM_STATE", first_id);
    assert(state.data.l[0] == 1);
    assert(state.data.l[1] == (long)XInternAtom(display, "_NET_WM_STATE_SKIP_TASKBAR", False));
    assert(state.data.l[2] == (long)XInternAtom(display, "_NET_WM_STATE_SKIP_PAGER", False));
  }
  wox_linux_desktop_resize(first, 241, 137);
  XWindowAttributes attributes;
  assert(XGetWindowAttributes(display, first_id, &attributes));
  int scale = gtk_widget_get_scale_factor(first);
  assert(attributes.width == 241 * scale && attributes.height == 137 * scale);
  assert(wox_linux_desktop_compositor_present(first) == 0);
  char selection[32];
  snprintf(selection, sizeof(selection), "_NET_WM_CM_S%d", DefaultScreen(display));
  XSetSelectionOwner(display, XInternAtom(display, selection, False), second_id, CurrentTime);
  assert(wox_linux_desktop_compositor_present(first) == 1);

  // Adapter state is attached to the GTK object and must not retain it after close.
  set_active(display, second_id);
  wox_linux_desktop_remember_focus(first);
  gpointer weak_first = first;
  g_object_add_weak_pointer(G_OBJECT(first), &weak_first);
  gtk_widget_destroy(first);
  g_object_unref(first);
  assert(weak_first == NULL);
  gtk_widget_destroy(second);
  g_object_unref(second);
  puts("Linux X11 adapter: passed");
  return 0;
}
