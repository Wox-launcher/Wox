//go:build wox_ghostty && cgo

#include "ghostty.h"
#include <stdlib.h>
#include <string.h>

struct WoxGhostty {
    GhosttyTerminal terminal;
    GhosttyRenderState render;
    GhosttyRenderStateRowIterator rows;
    GhosttyRenderStateRowCells cells;
    GhosttyKeyEncoder encoder;
    GhosttyKeyEvent key;
    GhosttySearch search;
    GhosttyTrackedGridRef command_start;
    char *search_needle;
    size_t search_needle_len;
    bool search_case_sensitive;
    int search_selected;
    uint8_t reply[65536];
    size_t reply_length;
};

static void write_reply(GhosttyTerminal terminal, void *userdata, const uint8_t *bytes, size_t length) {
    (void)terminal;
    WoxGhostty *model = userdata;
    if (length <= sizeof(model->reply) - model->reply_length) {
        memcpy(model->reply + model->reply_length, bytes, length);
        model->reply_length += length;
    }
}

WoxGhostty *wox_ghostty_new(uint16_t cols, uint16_t rows) {
    WoxGhostty *model = calloc(1, sizeof(*model));
    if (!model) return NULL;
    model->search_selected = -1;
    size_t scrollback = 1024 * 1024;
    if (ghostty_terminal_new(NULL, &model->terminal, cols, rows) != GHOSTTY_SUCCESS ||
        ghostty_terminal_set(model->terminal, GHOSTTY_TERMINAL_OPT_SCROLLBACK_MAX_BYTES, &scrollback) != GHOSTTY_SUCCESS ||
        ghostty_terminal_set(model->terminal, GHOSTTY_TERMINAL_OPT_USERDATA, model) != GHOSTTY_SUCCESS ||
        ghostty_terminal_set(model->terminal, GHOSTTY_TERMINAL_OPT_WRITE_PTY, write_reply) != GHOSTTY_SUCCESS ||
        ghostty_render_state_new(NULL, &model->render) != GHOSTTY_SUCCESS ||
        ghostty_render_state_row_iterator_new(NULL, &model->rows) != GHOSTTY_SUCCESS ||
        ghostty_render_state_row_cells_new(NULL, &model->cells) != GHOSTTY_SUCCESS ||
        ghostty_key_encoder_new(NULL, &model->encoder) != GHOSTTY_SUCCESS ||
        ghostty_key_event_new(NULL, &model->key) != GHOSTTY_SUCCESS ||
        ghostty_search_new(NULL, &model->search, model->terminal) != GHOSTTY_SUCCESS) {
        wox_ghostty_free(model);
        return NULL;
    }
    return model;
}

void wox_ghostty_free(WoxGhostty *model) {
    if (!model) return;
    free(model->search_needle);
    if (model->search) ghostty_search_free(model->search);
    if (model->command_start) ghostty_tracked_grid_ref_free(model->command_start);
    if (model->key) ghostty_key_event_free(model->key);
    if (model->encoder) ghostty_key_encoder_free(model->encoder);
    if (model->cells) ghostty_render_state_row_cells_free(model->cells);
    if (model->rows) ghostty_render_state_row_iterator_free(model->rows);
    if (model->render) ghostty_render_state_free(model->render);
    if (model->terminal) ghostty_terminal_free(model->terminal);
    free(model);
}

GhosttyResult wox_ghostty_resize(WoxGhostty *model, uint16_t cols, uint16_t rows, uint32_t width, uint32_t height) {
    return ghostty_terminal_resize(model->terminal, cols, rows, width, height);
}

const uint8_t *wox_ghostty_write(WoxGhostty *model, const uint8_t *bytes, size_t length, size_t *reply_length) {
    model->reply_length = 0;
    ghostty_terminal_vt_write(model->terminal, bytes, length);
    *reply_length = model->reply_length;
    return model->reply;
}

size_t wox_ghostty_key(WoxGhostty *model, GhosttyKey key, uint32_t codepoint, GhosttyMods mods, bool repeat, uint8_t *out, size_t capacity) {
    ghostty_key_encoder_set_from_terminal(model->encoder, model->terminal);
    ghostty_key_event_set_key(model->key, key);
    ghostty_key_event_set_unshifted_codepoint(model->key, codepoint);
    ghostty_key_event_set_mods(model->key, mods);
    ghostty_key_event_set_action(model->key, repeat ? GHOSTTY_KEY_ACTION_REPEAT : GHOSTTY_KEY_ACTION_PRESS);
    size_t length = 0;
    if (ghostty_key_encoder_encode(model->encoder, model->key, out, capacity, &length) != GHOSTTY_SUCCESS) return 0;
    return length;
}

size_t wox_ghostty_paste(WoxGhostty *model, char *data, size_t length, uint8_t *out, size_t capacity) {
    GhosttyTerminalModeConfig mode = {.mode = GHOSTTY_MODE_BRACKETED_PASTE};
    ghostty_terminal_get(model->terminal, GHOSTTY_TERMINAL_DATA_MODE, &mode);
    if (!mode.value && !ghostty_paste_is_safe(data, length)) return SIZE_MAX;
    size_t written = 0;
    if (ghostty_paste_encode(data, length, mode.value, out, capacity, &written) != GHOSTTY_SUCCESS) return 0;
    return written;
}

void wox_ghostty_scroll(WoxGhostty *model, int rows) {
    GhosttyTerminalScrollViewport action = {.tag = GHOSTTY_TERMINAL_SCROLL_VIEWPORT_DELTA, .value.delta = rows};
    ghostty_terminal_scroll_viewport(model->terminal, action);
}

void wox_ghostty_scroll_bottom(WoxGhostty *model) {
    GhosttyTerminalScrollViewport action = {.tag = GHOSTTY_TERMINAL_SCROLL_VIEWPORT_BOTTOM};
    ghostty_terminal_scroll_viewport(model->terminal, action);
}

static GhosttyPoint cursor_point(GhosttyTerminal terminal) {
    uint16_t x = 0, y = 0;
    ghostty_terminal_get(terminal, GHOSTTY_TERMINAL_DATA_CURSOR_X, &x);
    ghostty_terminal_get(terminal, GHOSTTY_TERMINAL_DATA_CURSOR_Y, &y);
    return (GhosttyPoint){.tag = GHOSTTY_POINT_TAG_ACTIVE, .value.coordinate = {.x = x, .y = y}};
}

void wox_ghostty_begin_command(WoxGhostty *model) {
    if (model->command_start) ghostty_tracked_grid_ref_free(model->command_start);
    model->command_start = NULL;
    ghostty_terminal_grid_ref_track(model->terminal, cursor_point(model->terminal), &model->command_start);
}

// Format the cells written between the shell's markers as styled VT sequences so history replays with color.
uint8_t *wox_ghostty_command_output(WoxGhostty *model, size_t *length) {
    GhosttyTrackedGridRef tracked = model->command_start;
    model->command_start = NULL;
    if (!tracked) return NULL;

    GhosttyTerminal terminal = model->terminal;
    GhosttySelection selection = {0};
    GhosttyPoint start = {.tag = GHOSTTY_POINT_TAG_SCREEN};
    GhosttyPoint end = {.tag = GHOSTTY_POINT_TAG_SCREEN};
    GhosttyResult found = ghostty_tracked_grid_ref_point(tracked, start.tag, &start.value.coordinate);
    ghostty_tracked_grid_ref_free(tracked);
    GhosttyGridRef cursor;
    if (found != GHOSTTY_SUCCESS ||
        ghostty_terminal_grid_ref(terminal, cursor_point(terminal), &cursor) != GHOSTTY_SUCCESS ||
        ghostty_terminal_point_from_grid_ref(terminal, &cursor, end.tag, &end.value.coordinate) != GHOSTTY_SUCCESS) return NULL;

    bool wrap = false;
    ghostty_terminal_get(terminal, GHOSTTY_TERMINAL_DATA_CURSOR_PENDING_WRAP, &wrap);
    if (!wrap) {
        // The cursor is normally one cell past the last character. Selections are inclusive.
        if (end.value.coordinate.x > 0) {
            end.value.coordinate.x--;
        } else if (end.value.coordinate.y > 0) {
            uint16_t cols = 0;
            ghostty_terminal_get(terminal, GHOSTTY_TERMINAL_DATA_COLS, &cols);
            end.value.coordinate.x = cols - 1;
            end.value.coordinate.y--;
        } else {
            return NULL;
        }
    }
    if (end.value.coordinate.y < start.value.coordinate.y ||
        (end.value.coordinate.y == start.value.coordinate.y && end.value.coordinate.x < start.value.coordinate.x) ||
        ghostty_terminal_grid_ref(terminal, start, &selection.start) != GHOSTTY_SUCCESS ||
        ghostty_terminal_grid_ref(terminal, end, &selection.end) != GHOSTTY_SUCCESS) return NULL;

    GhosttyFormatter formatter;
    if (ghostty_formatter_terminal_new(NULL, &formatter, terminal) != GHOSTTY_SUCCESS) return NULL;
    uint8_t *output = NULL;
    GhosttyFormatterFormat emit = GHOSTTY_FORMATTER_FORMAT_VT;
    GhosttyFormatterExtras extras = GHOSTTY_FORMATTER_EXTRAS_NONE;
    bool unwrap = true;
    if (ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_EMIT, &emit) == GHOSTTY_SUCCESS &&
        ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_EXTRAS, &extras) == GHOSTTY_SUCCESS &&
        ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_SELECTION, &selection) == GHOSTTY_SUCCESS &&
        ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_UNWRAP, &unwrap) == GHOSTTY_SUCCESS) {
        ghostty_formatter_format_alloc(formatter, NULL, &output, length);
    }
    ghostty_formatter_free(formatter);
    return output;
}

// Format the entire terminal buffer (scrollback + active screen) as styled VT or plain text.
uint8_t *wox_ghostty_screen_text(WoxGhostty *model, bool vt_format, size_t *length) {
    *length = 0;
    GhosttyFormatter formatter;
    if (ghostty_formatter_terminal_new(NULL, &formatter, model->terminal) != GHOSTTY_SUCCESS) return NULL;
    uint8_t *output = NULL;
    GhosttyFormatterFormat emit = vt_format ? GHOSTTY_FORMATTER_FORMAT_VT : GHOSTTY_FORMATTER_FORMAT_PLAIN;
    GhosttyFormatterExtras extras = GHOSTTY_FORMATTER_EXTRAS_NONE;
    bool unwrap = true;
    bool trim = true;
    if (ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_EMIT, &emit) == GHOSTTY_SUCCESS &&
        ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_EXTRAS, &extras) == GHOSTTY_SUCCESS &&
        ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_UNWRAP, &unwrap) == GHOSTTY_SUCCESS &&
        ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_TRIM, &trim) == GHOSTTY_SUCCESS) {
        ghostty_formatter_format_alloc(formatter, NULL, &output, length);
    }
    ghostty_formatter_free(formatter);
    return output;
}

// Collect search matches ordered top-to-bottom, optionally filtering for exact ASCII case.
static GhosttySelection *collect_search_matches(WoxGhostty *model, size_t *out_count) {
    *out_count = 0;
    if (!model->search || !model->search_needle || model->search_needle_len == 0) return NULL;
    if (ghostty_search_run(model->search) != GHOSTTY_SUCCESS) return NULL;

    GhosttySelectionBuffer buf = {0};
    GhosttyResult res = ghostty_search_get(model->search, GHOSTTY_SEARCH_DATA_MATCHES, &buf);
    if (res != GHOSTTY_OUT_OF_SPACE && res != GHOSTTY_SUCCESS) return NULL;
    if (buf.len == 0) return NULL;

    size_t raw_cap = buf.len;
    GhosttySelection *raw = calloc(raw_cap, sizeof(*raw));
    if (!raw) return NULL;
    buf.ptr = raw;
    buf.cap = raw_cap;
    if (ghostty_search_get(model->search, GHOSTTY_SEARCH_DATA_MATCHES, &buf) != GHOSTTY_SUCCESS || buf.len == 0) {
        free(raw);
        return NULL;
    }

    GhosttyFormatter formatter = NULL;
    if (model->search_case_sensitive) {
        if (ghostty_formatter_terminal_new(NULL, &formatter, model->terminal) == GHOSTTY_SUCCESS) {
            bool unwrap = true;
            bool trim = false;
            ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_UNWRAP, &unwrap);
            ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_TRIM, &trim);
        }
    }

    // Reverse Ghostty's newest-to-oldest order so match 1/N is top-most on screen.
    GhosttySelection *ordered = calloc(buf.len, sizeof(*ordered));
    if (!ordered) {
        if (formatter) ghostty_formatter_free(formatter);
        free(raw);
        return NULL;
    }
    size_t count = 0;
    for (size_t i = buf.len; i > 0; i--) {
        GhosttySelection sel = raw[i - 1];
        if (formatter) {
            if (ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_SELECTION, &sel) != GHOSTTY_SUCCESS) continue;
            uint8_t *text = NULL;
            size_t len = 0;
            bool exact = false;
            if (ghostty_formatter_format_alloc(formatter, NULL, &text, &len) == GHOSTTY_SUCCESS && text) {
                exact = (len == model->search_needle_len && memcmp(text, model->search_needle, len) == 0);
                ghostty_free(NULL, text, len);
            }
            if (!exact) continue;
        }
        ordered[count++] = sel;
    }
    if (formatter) ghostty_formatter_free(formatter);
    free(raw);
    if (count == 0) {
        free(ordered);
        return NULL;
    }
    *out_count = count;
    return ordered;
}

static void scroll_to_selection(WoxGhostty *model, const GhosttySelection *sel) {
    GhosttyPointCoordinate vp = {0};
    uint16_t rows = 0;
    ghostty_terminal_get(model->terminal, GHOSTTY_TERMINAL_DATA_ROWS, &rows);
    if (ghostty_terminal_point_from_grid_ref(model->terminal, &sel->start, GHOSTTY_POINT_TAG_VIEWPORT, &vp) == GHOSTTY_SUCCESS &&
        vp.y < rows) {
        return;
    }
    GhosttyPointCoordinate screen = {0};
    if (ghostty_terminal_point_from_grid_ref(model->terminal, &sel->start, GHOSTTY_POINT_TAG_SCREEN, &screen) == GHOSTTY_SUCCESS) {
        size_t target = screen.y > 2 ? (size_t)(screen.y - 2) : 0;
        GhosttyTerminalScrollViewport action = {.tag = GHOSTTY_TERMINAL_SCROLL_VIEWPORT_ROW, .value.row = target};
        ghostty_terminal_scroll_viewport(model->terminal, action);
    }
}

void wox_ghostty_search_set(WoxGhostty *model, const char *needle, size_t length, bool case_sensitive) {
    free(model->search_needle);
    model->search_needle = NULL;
    model->search_needle_len = 0;
    model->search_case_sensitive = case_sensitive;
    model->search_selected = -1;

    if (!needle || length == 0) {
        ghostty_search_set(model->search, GHOSTTY_SEARCH_OPT_NEEDLE, NULL);
        return;
    }
    model->search_needle = malloc(length + 1);
    if (!model->search_needle) return;
    memcpy(model->search_needle, needle, length);
    model->search_needle[length] = '\0';
    model->search_needle_len = length;

    GhosttyString query = {.ptr = (const uint8_t *)model->search_needle, .len = length};
    ghostty_search_set(model->search, GHOSTTY_SEARCH_OPT_NEEDLE, &query);

    size_t count = 0;
    GhosttySelection *matches = collect_search_matches(model, &count);
    if (matches && count > 0) {
        model->search_selected = 0;
        scroll_to_selection(model, &matches[0]);
    }
    free(matches);
}

void wox_ghostty_search_move(WoxGhostty *model, int delta) {
    size_t count = 0;
    GhosttySelection *matches = collect_search_matches(model, &count);
    if (!matches || count == 0) {
        model->search_selected = -1;
        free(matches);
        return;
    }
    int total = (int)count;
    if (model->search_selected < 0 || model->search_selected >= total) {
        model->search_selected = 0;
    } else {
        model->search_selected = ((model->search_selected + delta) % total + total) % total;
    }
    scroll_to_selection(model, &matches[model->search_selected]);
    free(matches);
}

static void mark_selection_in_viewport(GhosttyTerminal terminal, const GhosttySelection *sel, uint8_t flag, WoxGhosttyCell *grid, uint16_t cols, uint16_t rows) {
    GhosttyPointCoordinate start_screen = {0}, end_screen = {0};
    if (ghostty_terminal_point_from_grid_ref(terminal, &sel->start, GHOSTTY_POINT_TAG_SCREEN, &start_screen) != GHOSTTY_SUCCESS ||
        ghostty_terminal_point_from_grid_ref(terminal, &sel->end, GHOSTTY_POINT_TAG_SCREEN, &end_screen) != GHOSTTY_SUCCESS) {
        return;
    }
    if (start_screen.y > end_screen.y || (start_screen.y == end_screen.y && start_screen.x > end_screen.x)) {
        GhosttyPointCoordinate tmp = start_screen;
        start_screen = end_screen;
        end_screen = tmp;
    }
    GhosttyGridRef top_ref;
    GhosttyPointCoordinate top_screen = {0};
    GhosttyPoint vp_top = {.tag = GHOSTTY_POINT_TAG_VIEWPORT, .value.coordinate = {.x = 0, .y = 0}};
    if (ghostty_terminal_grid_ref(terminal, vp_top, &top_ref) != GHOSTTY_SUCCESS ||
        ghostty_terminal_point_from_grid_ref(terminal, &top_ref, GHOSTTY_POINT_TAG_SCREEN, &top_screen) != GHOSTTY_SUCCESS) {
        return;
    }
    uint32_t vp_start_y = top_screen.y;
    uint32_t vp_end_y = vp_start_y + rows;
    if (end_screen.y < vp_start_y || start_screen.y >= vp_end_y) return;

    uint32_t y_from = start_screen.y > vp_start_y ? start_screen.y : vp_start_y;
    uint32_t y_to = end_screen.y < vp_end_y ? end_screen.y : (vp_end_y - 1);
    for (uint32_t y = y_from; y <= y_to; y++) {
        uint16_t x_from = (y == start_screen.y) ? start_screen.x : 0;
        uint16_t x_to = (y == end_screen.y) ? end_screen.x : (cols - 1);
        if (x_to >= cols) x_to = cols - 1;
        uint16_t row = (uint16_t)(y - vp_start_y);
        for (uint16_t x = x_from; x <= x_to; x++) {
            WoxGhosttyCell *cell = grid + (size_t)row * cols + x;
            if (flag > cell->search) cell->search = flag;
        }
    }
}

static uint32_t color(GhosttyRenderStateRowCells cells, GhosttyRenderStateRowCellsData key) {
    GhosttyColorRgb rgb;
    if (ghostty_render_state_row_cells_get(cells, key, &rgb) != GHOSTTY_SUCCESS) return 0;
    return (uint32_t)rgb.r << 24 | (uint32_t)rgb.g << 16 | (uint32_t)rgb.b << 8 | 255;
}

// Copy visible cells in one cgo call. Each cell owns its UTF-8 until the next frame.
bool wox_ghostty_frame(WoxGhostty *model, WoxGhosttyCell *grid, uint16_t cols, uint16_t rows, GhosttyRenderStateCursor *cursor, int *search_total, int *search_index) {
    *search_total = 0;
    *search_index = -1;
    if (ghostty_render_state_update(model->render, model->terminal) != GHOSTTY_SUCCESS) return false;
    if (ghostty_render_state_get(model->render, GHOSTTY_RENDER_STATE_DATA_ROW_ITERATOR, &model->rows) != GHOSTTY_SUCCESS) return false;
    ghostty_render_state_get(model->render, GHOSTTY_RENDER_STATE_DATA_CURSOR, cursor);
    memset(grid, 0, (size_t)cols * rows * sizeof(*grid));
    for (uint16_t y = 0; y < rows && ghostty_render_state_row_iterator_next(model->rows); y++) {
        if (ghostty_render_state_row_get(model->rows, GHOSTTY_RENDER_STATE_ROW_DATA_CELLS, &model->cells) != GHOSTTY_SUCCESS) continue;
        for (uint16_t x = 0; x < cols && ghostty_render_state_row_cells_next(model->cells); x++) {
            WoxGhosttyCell *cell = grid + (size_t)y * cols + x;
            GhosttyCell raw;
            if (ghostty_render_state_row_cells_get(model->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_RAW, &raw) == GHOSTTY_SUCCESS) {
                ghostty_cell_get(raw, GHOSTTY_CELL_DATA_WIDE, &cell->width);
            }
            GhosttyBuffer text = {.ptr = cell->text, .cap = sizeof(cell->text)};
            GhosttyResult result = ghostty_render_state_row_cells_get(model->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_GRAPHEMES_UTF8, &text);
            if (result == GHOSTTY_SUCCESS) cell->length = (uint8_t)text.len;
            if (result == GHOSTTY_OUT_OF_SPACE) {
                // Bound the bridge's storage for unusually long combining sequences.
                memcpy(cell->text, "\xEF\xBF\xBD", 3);
                cell->length = 3;
            }
            GhosttyStyle style = {0};
            if (ghostty_render_state_row_cells_get(model->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_STYLE, &style) == GHOSTTY_SUCCESS) {
                cell->style = style.flags;
            }
            cell->fg = color(model->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_FG_COLOR);
            cell->bg = color(model->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_BG_COLOR);
        }
    }

    if (model->search_needle && model->search_needle_len > 0) {
        size_t count = 0;
        GhosttySelection *matches = collect_search_matches(model, &count);
        if (matches && count > 0) {
            int total = (int)count;
            if (model->search_selected < 0 || model->search_selected >= total) {
                model->search_selected = 0;
            }
            *search_total = total;
            *search_index = model->search_selected;
            for (size_t i = 0; i < count; i++) {
                uint8_t flag = ((int)i == model->search_selected) ? 2 : 1;
                mark_selection_in_viewport(model->terminal, &matches[i], flag, grid, cols, rows);
            }
        } else {
            model->search_selected = -1;
        }
        free(matches);
    }
    return true;
}
