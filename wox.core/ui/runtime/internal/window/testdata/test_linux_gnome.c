#include <assert.h>
#include "../native_linux_gnome.c"

// Exercise GTK event order without opening a display or registering global shortcuts.
int32_t woxGoLinuxPreserveMoveFocus(int32_t wayland) {
  return wayland;
}

static void count_blur(gpointer data) {
  (*(int *)data)++;
}

int main(void) {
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
