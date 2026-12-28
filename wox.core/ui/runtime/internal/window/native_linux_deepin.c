//go:build linux

#include "native_linux_desktop.h"

#ifdef GDK_WINDOWING_X11
#include <gdk/gdkx.h>
#endif

// Deepin's X11 compositor can paint an empty second GL area as opaque black.
// Keep the normal overlay on other desktops and in native Wayland sessions.
bool wox_linux_desktop_uses_single_overlay_surface(GtkWidget *widget) {
#ifdef GDK_WINDOWING_X11
  if (widget == NULL || !GDK_IS_X11_DISPLAY(gtk_widget_get_display(widget)) ||
      g_strcmp0(g_getenv("XDG_SESSION_TYPE"), "wayland") == 0) {
    return false;
  }
  const char *desktop = g_getenv("XDG_CURRENT_DESKTOP");
  if (desktop == NULL || *desktop == '\0') desktop = g_getenv("XDG_SESSION_DESKTOP");
  if (desktop == NULL || *desktop == '\0') desktop = g_getenv("DESKTOP_SESSION");
  if (desktop == NULL) return false;

  g_auto(GStrv) names = g_strsplit(desktop, ":", -1);
  for (int i = 0; names[i] != NULL; ++i) {
    if (g_ascii_strcasecmp(names[i], "Deepin") == 0 || g_ascii_strcasecmp(names[i], "DDE") == 0 ||
        g_ascii_strcasecmp(names[i], "deepin-x11") == 0) {
      return true;
    }
  }
#else
  (void)widget;
#endif
  return false;
}
