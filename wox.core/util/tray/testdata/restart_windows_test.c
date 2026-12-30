// Use the real window procedure with an in-memory notification area.
#define UNICODE
#define _UNICODE
#define COBJMACROS
#include <windows.h>
#include <shellapi.h>
#include <assert.h>

static NOTIFYICONDATAW icons[3];
static UINT adds;

// Explorer forgets both the icon and its callback version when it restarts.
static BOOL notifyIcon(DWORD operation, NOTIFYICONDATAW *data)
{
	assert(data->uID == 1 || data->uID == 1000 || data->uID == 1001);
	NOTIFYICONDATAW *icon = &icons[data->uID == 1 ? 0 : data->uID - 999];
	switch (operation)
	{
	case NIM_MODIFY:
		return icon->hWnd != NULL;
	case NIM_ADD:
		assert(icon->hWnd == NULL);
		*icon = *data;
		icon->uVersion = 0;
		adds++;
		return TRUE;
	case NIM_SETVERSION:
		assert(icon->hWnd == data->hWnd);
		icon->uVersion = data->uVersion;
		return TRUE;
	case NIM_DELETE:
		*icon = (NOTIFYICONDATAW){0};
		return TRUE;
	default:
		assert(FALSE);
		return FALSE;
	}
}

#define Shell_NotifyIconW notifyIcon
#include "../tray_windows.c"
#include "../menu_windows.c"

int trayMenuIsDark(void)
{
	return 0;
}

void reportClick(UINT_PTR id)
{
	(void)id;
}

void reportLeftClick(void) {}

void reportQueryClick(UINT_PTR id, int x, int y, int width, int height, char *display)
{
	(void)id;
	(void)x;
	(void)y;
	(void)width;
	(void)height;
	(void)display;
}

// Deliver the broadcast only to the test window and drain any deferred work.
static void taskbarCreated(void)
{
	UINT message = RegisterWindowMessageW(L"TaskbarCreated");
	assert(message != 0);
	SendMessageW(hwnd, message, 0, 0);
	MSG pending;
	while (PeekMessageW(&pending, hwnd, WM_APP, 0xBFFF, PM_REMOVE))
		DispatchMessageW(&pending);
}

// Verify recovery, repeated broadcasts, and removal before the window closes.
int main(void)
{
	WNDCLASSW wc = {0};
	wc.lpfnWndProc = WindowProc;
	wc.hInstance = GetModuleHandleW(NULL);
	wc.lpszClassName = L"TrayRestartTest";
	assert(RegisterClassW(&wc));
	hwnd = CreateWindowW(wc.lpszClassName, L"", WS_OVERLAPPED, 0, 0, 2, 2, NULL, NULL, wc.hInstance, NULL);
	assert(hwnd != NULL);
	setTrayIcon("Wox", CopyIcon(LoadIconW(NULL, IDI_APPLICATION)));
	addQueryTrayIcon(1000, "", "First query", 10000, "Edit");
	addQueryTrayIcon(1001, "", "Second query", 0, NULL);
	assert(adds == 3);
	assert(wcscmp(icons[0].szTip, L"Wox") == 0);
	assert(wcscmp(icons[1].szTip, L"First query") == 0);
	assert(wcscmp(icons[2].szTip, L"Second query") == 0);
	NOTIFYICONDATAW original[3];
	memcpy(original, icons, sizeof(icons));

	ZeroMemory(icons, sizeof(icons));
	taskbarCreated();
	assert(adds == 6);
	for (int i = 0; i < 3; i++)
	{
		assert(icons[i].hWnd == hwnd);
		assert(icons[i].hIcon == original[i].hIcon && icons[i].hIcon != NULL);
		assert(icons[i].uFlags == (NIF_MESSAGE | NIF_ICON | NIF_TIP));
		assert(icons[i].uCallbackMessage == original[i].uCallbackMessage);
		assert(icons[i].uVersion == NOTIFYICON_VERSION_4);
		assert(wcscmp(icons[i].szTip, original[i].szTip) == 0);
	}
	taskbarCreated();
	assert(adds == 6);

	clearQueryTrayIcons();
	ZeroMemory(icons, sizeof(icons));
	taskbarCreated();
	assert(adds == 7 && icons[0].hWnd == hwnd);
	removeTrayIcon();
	taskbarCreated();
	assert(adds == 7 && icons[0].hWnd == NULL);
	DestroyWindow(hwnd);
	return 0;
}
