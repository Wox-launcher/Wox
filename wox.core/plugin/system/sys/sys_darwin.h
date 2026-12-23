#ifndef WOX_SYS_DARWIN_H
#define WOX_SYS_DARWIN_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
	uint64_t id;
	int32_t type;
} wox_sys_space_info;

int wox_sys_has_core_dock_send_notification(void);
int wox_sys_show_desktop(void);
uint64_t wox_sys_get_active_space(void);
int wox_sys_list_active_display_spaces(wox_sys_space_info *out_spaces, int max_spaces, uint64_t *out_active_space_id);
int wox_sys_post_symbolic_hotkey(int32_t hotkey_id);
int wox_sys_is_show_desktop_overlay_active(void);

#ifdef __cplusplus
}
#endif

#endif
