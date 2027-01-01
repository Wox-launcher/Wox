#ifndef WOX_POPUP_LINUX_WAYLAND_H
#define WOX_POPUP_LINUX_WAYLAND_H

#include "native_linux.h"
#include <gtk/gtk.h>
#include <math.h>
#include <stdbool.h>

// On GTK 3, move_to_rect before map selects xdg_popup without a seat grab.
// GTK converts logical units to buffer pixels using the parent's output scale.
static void wox_linux_position_popup(GtkWidget *widget, WoxLinuxPopup popup, int inset) {
  GdkRectangle anchor = {(int)floorf(popup.x), (int)floorf(popup.y) + inset,
                         (int)ceilf(popup.x + popup.width) - (int)floorf(popup.x),
                         (int)ceilf(popup.y + popup.height) - (int)floorf(popup.y)};
  GdkGravity edge = GDK_GRAVITY_NORTH, opposite = GDK_GRAVITY_SOUTH;
  GdkAnchorHints hints = GDK_ANCHOR_FLIP_Y | GDK_ANCHOR_SLIDE_X;
  int gap = (int)roundf(popup.gap);
  int dx = 0, dy = -gap;
  if (popup.side == WOX_POPUP_BOTTOM) {
    edge = GDK_GRAVITY_SOUTH;
    opposite = GDK_GRAVITY_NORTH;
    dy = gap;
  } else if (popup.side == WOX_POPUP_LEFT || popup.side == WOX_POPUP_RIGHT) {
    bool left = popup.side == WOX_POPUP_LEFT;
    edge = left ? GDK_GRAVITY_WEST : GDK_GRAVITY_EAST;
    opposite = left ? GDK_GRAVITY_EAST : GDK_GRAVITY_WEST;
    hints = GDK_ANCHOR_FLIP_X | GDK_ANCHOR_SLIDE_Y;
    dx = left ? -gap : gap;
    dy = 0;
  }
  gdk_window_move_to_rect(gtk_widget_get_window(widget), &anchor, edge, opposite, hints, dx, dy);
}

#endif
