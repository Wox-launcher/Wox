#define UNICODE
#define _UNICODE
#define COBJMACROS
#include <windows.h>
#include <shellapi.h>
#include <shobjidl.h>
#include <stdlib.h>
#include "menu_windows.h"

NOTIFYICONDATA nid;
HMENU hMenu;
UINT_PTR nextMenuId = 1;
HWND hwnd;
UINT queryIconCount = 0;
static NOTIFYICONDATA queryIcons[256];
// Go can replace or remove icons while the tray thread is restoring them.
static SRWLOCK trayIconLock = SRWLOCK_INIT;
static UINT taskbarCreatedMessage;
UINT queryIconMenuIds[256] = {0};
wchar_t *queryIconMenuTitles[256] = {0};
DWORD lastActivateTick = 0;
UINT lastActivateMessage = 0;
UINT lastActivateIconId = 0;
UINT lastActivateEventCode = 0;
BOOL trayComInitialized = FALSE;
static HANDLE trayPreviousDpiContext = NULL;
typedef HANDLE(WINAPI *SetThreadDpiAwarenessContextFunc)(HANDLE);

void reportClick(UINT_PTR menuId);
void reportLeftClick();
void reportQueryClick(UINT_PTR iconId, int x, int y, int width, int height, char *displayId);
void clearQueryTrayIcons();

static int findQueryIconIndex(UINT iconId)
{
	for (UINT i = 0; i < queryIconCount; i++)
	{
		if (queryIcons[i].uID == iconId)
		{
			return (int)i;
		}
	}
	return -1;
}

static void showQueryIconMenu(UINT iconId)
{
	if (hwnd == NULL)
	{
		return;
	}

	HMENU queryMenu = CreatePopupMenu();
	if (queryMenu == NULL)
	{
		return;
	}

	// Copy the title into the native menu before a settings refresh can free it.
	AcquireSRWLockShared(&trayIconLock);
	int index = findQueryIconIndex(iconId);
	BOOL added = FALSE;
	if (index >= 0 && queryIconMenuIds[index] != 0 && queryIconMenuTitles[index] != NULL)
		added = AppendMenuW(queryMenu, MF_STRING, queryIconMenuIds[index], queryIconMenuTitles[index]);
	ReleaseSRWLockShared(&trayIconLock);
	if (!added)
	{
		DestroyMenu(queryMenu);
		return;
	}

	POINT p;
	GetCursorPos(&p);
	UINT command = trayTrackPopupMenu(hwnd, queryMenu, p);
	DestroyMenu(queryMenu);
	if (command != 0)
		reportClick(command);
}

static BOOL isTrayActivateEvent(UINT eventCode)
{
	return eventCode == NIN_SELECT || eventCode == NIN_KEYSELECT || eventCode == WM_LBUTTONUP;
}

static BOOL isDuplicateTrayActivateEvent(UINT callbackMessage, UINT iconId, UINT eventCode)
{
	if (!isTrayActivateEvent(eventCode))
	{
		return FALSE;
	}

	DWORD now = GetTickCount();
	BOOL isSelectPair = (eventCode == NIN_SELECT && lastActivateEventCode == WM_LBUTTONUP) ||
						(eventCode == WM_LBUTTONUP && lastActivateEventCode == NIN_SELECT);
	BOOL isSameTarget = lastActivateMessage == callbackMessage && lastActivateIconId == iconId;
	BOOL isRecentPair = now - lastActivateTick <= 250;

	lastActivateTick = now;
	lastActivateMessage = callbackMessage;
	lastActivateIconId = iconId;
	lastActivateEventCode = eventCode;

	return isSameTarget && isSelectPair && isRecentPair;
}

void addMenuItem(UINT_PTR menuId, const char *title)
{
	int len = MultiByteToWideChar(CP_UTF8, 0, title, -1, NULL, 0);
	wchar_t *wTitle = (wchar_t *)malloc(len * sizeof(wchar_t));
	MultiByteToWideChar(CP_UTF8, 0, title, -1, wTitle, len);

	AppendMenuW(hMenu, MF_STRING, menuId, wTitle);
	free(wTitle);
}

void addMenuSeparator(void)
{
	AppendMenuW(hMenu, MF_SEPARATOR, 0, NULL);
}

// Keep the full registration, including the tooltip, for the lifetime of each icon.
static NOTIFYICONDATA trayIconData(UINT id, UINT callback, const char *tooltip, HICON icon)
{
	NOTIFYICONDATA data = {0};
	data.cbSize = sizeof(data);
	data.hWnd = hwnd;
	data.uID = id;
	data.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
	data.uCallbackMessage = callback;
	data.hIcon = icon;
	data.uVersion = NOTIFYICON_VERSION_4;
	if (tooltip != NULL)
		MultiByteToWideChar(CP_UTF8, 0, tooltip, -1, data.szTip, ARRAYSIZE(data.szTip));
	return data;
}

// TaskbarCreated can also signal a DPI change with the existing icons still present.
static void registerTrayIcon(NOTIFYICONDATA *data)
{
	if (Shell_NotifyIcon(NIM_MODIFY, data) || Shell_NotifyIcon(NIM_ADD, data))
		Shell_NotifyIcon(NIM_SETVERSION, data);
}

void setTrayIcon(const char *tooltip, HICON icon)
{
	nid = trayIconData(1, WM_APP + 1, tooltip, icon);
	registerTrayIcon(&nid);
}

void removeTrayIcon()
{
	clearQueryTrayIcons();
	AcquireSRWLockExclusive(&trayIconLock);
	Shell_NotifyIcon(NIM_DELETE, &nid);
	// Ignore pending recovery messages until WM_CLOSE destroys the window.
	nid.hWnd = NULL;
	ReleaseSRWLockExclusive(&trayIconLock);
	if (hwnd != NULL)
	{
		PostMessage(hwnd, WM_CLOSE, 0, 0);
	}
}

// Native menu tracking and GDI resources stay on the tray's owning thread.
void showMenu()
{
	if (hwnd != NULL)
		PostMessageW(hwnd, WM_APP + 3, 0, 0);
}

static void showMainMenu(void)
{
	if (hwnd == NULL || hMenu == NULL)
	{
		return;
	}

	POINT p;
	GetCursorPos(&p);
	UINT command = trayTrackPopupMenu(hwnd, hMenu, p);
	if (command != 0)
		reportClick(command);
}

LRESULT CALLBACK WindowProc(HWND hwnd, UINT uMsg, WPARAM wParam, LPARAM lParam)
{
	if (taskbarCreatedMessage != 0 && uMsg == taskbarCreatedMessage)
	{
		// Return from Explorer's broadcast before making synchronous calls back into it.
		PostMessageW(hwnd, WM_APP + 4, 0, 0);
		return 0;
	}

	switch (uMsg)
	{
	case WM_CREATE:
		taskbarCreatedMessage = RegisterWindowMessageW(L"TaskbarCreated");
		break;
	case WM_APP + 4:
		AcquireSRWLockExclusive(&trayIconLock);
		if (nid.hWnd == hwnd)
		{
			registerTrayIcon(&nid);
			for (UINT i = 0; i < queryIconCount; i++)
				registerTrayIcon(&queryIcons[i]);
		}
		ReleaseSRWLockExclusive(&trayIconLock);
		break;
	case WM_MEASUREITEM:
		if (trayMeasureMenuItem((MEASUREITEMSTRUCT *)lParam))
			return TRUE;
		return DefWindowProc(hwnd, uMsg, wParam, lParam);
	case WM_DRAWITEM:
		if (trayDrawMenuItem((DRAWITEMSTRUCT *)lParam))
			return TRUE;
		return DefWindowProc(hwnd, uMsg, wParam, lParam);
	case WM_MENUCHAR:
		return trayMenuChar((HMENU)lParam, LOWORD(wParam));
	case WM_APP + 3:
		showMainMenu();
		break;
	case WM_APP + 1:
	{
		UINT eventCode = LOWORD((DWORD)lParam);
		if (eventCode == WM_CONTEXTMENU || eventCode == WM_RBUTTONUP)
		{
			showMainMenu();
		}
		else if (!isDuplicateTrayActivateEvent(WM_APP + 1, 1, eventCode) && isTrayActivateEvent(eventCode))
		{
			reportLeftClick();
		}
		break;
	}
	case WM_APP + 2:
	{
		UINT eventCode = LOWORD((DWORD)lParam);
		UINT iconId = HIWORD((DWORD)lParam);
		if (iconId == 0)
		{
			iconId = (UINT)wParam;
		}

		if (!isDuplicateTrayActivateEvent(WM_APP + 2, iconId, eventCode) && isTrayActivateEvent(eventCode))
		{
			NOTIFYICONIDENTIFIER nidIdentifier = {0};
			nidIdentifier.cbSize = sizeof(NOTIFYICONIDENTIFIER);
			nidIdentifier.hWnd = hwnd;
			nidIdentifier.uID = iconId;

			RECT rect;
			HRESULT hr = Shell_NotifyIconGetRect(&nidIdentifier, &rect);
			if (SUCCEEDED(hr))
			{
				HMONITOR hMonitor = MonitorFromRect(&rect, MONITOR_DEFAULTTONEAREST);
				UINT dpi = 96;

				HMODULE shcore = LoadLibraryA("Shcore.dll");
				if (shcore)
				{
					typedef HRESULT(WINAPI * GetDpiForMonitorFunc)(HMONITOR, int, UINT *, UINT *);
					GetDpiForMonitorFunc getDpiForMonitor = (GetDpiForMonitorFunc)GetProcAddress(shcore, "GetDpiForMonitor");
					if (getDpiForMonitor)
					{
						UINT dpiX = 96, dpiY = 96;
						if (SUCCEEDED(getDpiForMonitor(hMonitor, 0, &dpiX, &dpiY)))
						{
							dpi = dpiX;
						}
					}
					FreeLibrary(shcore);
				}

				float scale = (float)dpi / 96.0f;
				int x = (int)(rect.left / scale);
				int y = (int)(rect.top / scale);
				int width = (int)((rect.right - rect.left) / scale);
				int height = (int)((rect.bottom - rect.top) / scale);

				MONITORINFOEXW monitorInfo = {0};
				monitorInfo.cbSize = sizeof(monitorInfo);
				char displayId[64] = {0};
				if (GetMonitorInfoW(hMonitor, (MONITORINFO *)&monitorInfo))
				{
					WideCharToMultiByte(CP_UTF8, 0, monitorInfo.szDevice, -1, displayId, sizeof(displayId), NULL, NULL);
				}
				reportQueryClick((UINT_PTR)iconId, x, y, width, height, displayId);
			}
			else
			{
				int anchorX = (int)(short)LOWORD((DWORD)wParam);
				int anchorY = (int)(short)HIWORD((DWORD)wParam);
				reportQueryClick((UINT_PTR)iconId, anchorX, anchorY, 0, 0, "");
			}
		}
		else if (eventCode == WM_CONTEXTMENU || eventCode == WM_RBUTTONUP)
		{
			showQueryIconMenu(iconId);
		}
		break;
	}
	case WM_COMMAND:
		if (lParam == 0)
		{
			reportClick(wParam);
		}
		break;
	case WM_DESTROY:
		if (hMenu != NULL)
		{
			DestroyMenu(hMenu);
			hMenu = NULL;
		}
		if (nid.hIcon != NULL)
		{
			DestroyIcon(nid.hIcon);
			nid.hIcon = NULL;
		}
		hwnd = NULL;
		nextMenuId = 1;
		if (trayComInitialized)
		{
			CoUninitialize();
			trayComInitialized = FALSE;
		}
		PostQuitMessage(0);
		break;
	default:
		return DefWindowProc(hwnd, uMsg, wParam, lParam);
	}
	return 0;
}

HICON loadIcon(const char *iconName)
{
	int len = MultiByteToWideChar(CP_UTF8, 0, iconName, -1, NULL, 0);
	wchar_t *wIconName = (wchar_t *)malloc(len * sizeof(wchar_t));
	MultiByteToWideChar(CP_UTF8, 0, iconName, -1, wIconName, len);

	HICON icon = (HICON)LoadImageW(NULL, wIconName, IMAGE_ICON, 32, 32, LR_LOADFROMFILE);
	free(wIconName);

	if (icon == NULL)
	{
		icon = LoadIcon(NULL, IDI_APPLICATION);
	}
	return icon;
}

void init(const char *iconName, const char *tooltip)
{
	// Debug builds may not embed the application manifest. Keep this thread PMv2 too.
	SetThreadDpiAwarenessContextFunc setThreadDpiAwarenessContext =
		(SetThreadDpiAwarenessContextFunc)GetProcAddress(GetModuleHandleW(L"user32.dll"), "SetThreadDpiAwarenessContext");
	if (setThreadDpiAwarenessContext != NULL)
		trayPreviousDpiContext = setThreadDpiAwarenessContext((HANDLE)-4);
	// ITaskbarList must be used from an initialized COM apartment on this
	// long-lived tray thread, then balanced when its message loop exits.
	HRESULT coInitResult = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
	trayComInitialized = SUCCEEDED(coInitResult);
	hMenu = CreatePopupMenu();
	nextMenuId = 1;
	HICON icon = loadIcon(iconName);

	WNDCLASSW wc = {0};
	wc.lpfnWndProc = WindowProc;
	wc.hInstance = GetModuleHandle(NULL);
	wc.lpszClassName = L"WoxWindowClass";
	RegisterClassW(&wc);

	// Keep Wox under Task Manager's Apps group even while the launcher is hidden.
	// Windows 11 ignores zero-sized or off-screen helper windows, so this HWND must
	// remain visible on-screen; layering makes its 2x2 surface fully transparent.
	hwnd = CreateWindowExW(WS_EX_APPWINDOW | WS_EX_TOOLWINDOW | WS_EX_LAYERED, L"WoxWindowClass", L"Wox",
						   WS_CLIPCHILDREN | WS_CLIPSIBLINGS | WS_SYSMENU, 0, 0, 2, 2, NULL, NULL, wc.hInstance, NULL);

	if (hwnd == NULL)
	{
		if (trayComInitialized)
		{
			CoUninitialize();
			trayComInitialized = FALSE;
		}
		return;
	}

	SetLayeredWindowAttributes(hwnd, 0, 0, LWA_ALPHA);
	ShowWindow(hwnd, SW_SHOWNOACTIVATE);
	// APPWINDOW is required for the Apps classification, but also makes the helper
	// eligible for shell switching. DeleteTab preserves Apps grouping while keeping
	// this invisible presence out of the taskbar and Alt+Tab.
	ITaskbarList *taskbarList = NULL;
	if (SUCCEEDED(CoCreateInstance(&CLSID_TaskbarList, NULL, CLSCTX_INPROC_SERVER, &IID_ITaskbarList, (void **)&taskbarList)))
	{
		if (SUCCEEDED(ITaskbarList_HrInit(taskbarList)))
		{
			ITaskbarList_DeleteTab(taskbarList, hwnd);
		}
		ITaskbarList_Release(taskbarList);
	}
	setTrayIcon(tooltip, icon);
}

void runMessageLoop()
{
	MSG msg;
	while (GetMessage(&msg, NULL, 0, 0) > 0)
	{
		TranslateMessage(&msg);
		DispatchMessage(&msg);
	}
	// Go can reuse this OS thread after UnlockOSThread; do not leak its DPI override.
	if (trayPreviousDpiContext != NULL)
	{
		SetThreadDpiAwarenessContextFunc setThreadDpiAwarenessContext =
			(SetThreadDpiAwarenessContextFunc)GetProcAddress(GetModuleHandleW(L"user32.dll"), "SetThreadDpiAwarenessContext");
		setThreadDpiAwarenessContext(trayPreviousDpiContext);
		trayPreviousDpiContext = NULL;
	}
}

void addQueryTrayIcon(UINT id, const char *iconName, const char *tooltip, UINT menuId, const char *menuTitle)
{
	AcquireSRWLockExclusive(&trayIconLock);
	if (queryIconCount >= ARRAYSIZE(queryIcons) || nid.hWnd == NULL)
	{
		ReleaseSRWLockExclusive(&trayIconLock);
		return;
	}

	queryIcons[queryIconCount] = trayIconData(id, WM_APP + 2, tooltip, loadIcon(iconName));
	registerTrayIcon(&queryIcons[queryIconCount]);
	queryIconMenuIds[queryIconCount] = menuId;
	if (menuId != 0 && menuTitle != NULL && menuTitle[0] != '\0')
	{
		int menuLen = MultiByteToWideChar(CP_UTF8, 0, menuTitle, -1, NULL, 0);
		if (menuLen > 0)
		{
			queryIconMenuTitles[queryIconCount] = (wchar_t *)malloc(menuLen * sizeof(wchar_t));
			MultiByteToWideChar(CP_UTF8, 0, menuTitle, -1, queryIconMenuTitles[queryIconCount], menuLen);
		}
	}
	queryIconCount++;
	ReleaseSRWLockExclusive(&trayIconLock);
}

void clearQueryTrayIcons()
{
	AcquireSRWLockExclusive(&trayIconLock);
	for (UINT i = 0; i < queryIconCount; i++)
	{
		Shell_NotifyIcon(NIM_DELETE, &queryIcons[i]);
		if (queryIcons[i].hIcon != NULL)
			DestroyIcon(queryIcons[i].hIcon);
		queryIcons[i] = (NOTIFYICONDATA){0};
		if (queryIconMenuTitles[i] != NULL)
		{
			free(queryIconMenuTitles[i]);
			queryIconMenuTitles[i] = NULL;
		}
		queryIconMenuIds[i] = 0;
	}
	queryIconCount = 0;
	ReleaseSRWLockExclusive(&trayIconLock);
}
