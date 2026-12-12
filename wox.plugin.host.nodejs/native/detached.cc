// Windows detached launches use the same Node streams and a real process handle.
// The only lifetime owned by the host is its handle to the application.
#include <node_api.h>
#include <uv.h>
#include <windows.h>
#include <delayimp.h>
#include <memory>
#include <array>
#include <cstdint>
#include <cstring>
#include <string>
#include <vector>

namespace {
struct WinError { DWORD code; };
void check(napi_status status) {
  if (status != napi_ok) throw WinError{ERROR_INVALID_PARAMETER};
}

struct Handle {
  HANDLE value = nullptr;
  ~Handle() { if (value && value != INVALID_HANDLE_VALUE) CloseHandle(value); }
  Handle() = default;
  Handle(const Handle&) = delete;
  Handle& operator=(const Handle&) = delete;
};

napi_value number(napi_env env, int64_t value) {
  napi_value result;
  check(napi_create_int64(env, value, &result));
  return result;
}

std::wstring wide(napi_env env, napi_value value) {
  size_t length;
  check(napi_get_value_string_utf16(env, value, nullptr, 0, &length));
  std::vector<char16_t> buffer(length + 1);
  check(napi_get_value_string_utf16(env, value, buffer.data(), buffer.size(), &length));
  return std::wstring(reinterpret_cast<wchar_t*>(buffer.data()), length);
}

template<size_t N> std::array<napi_value, N> arguments(napi_env env, napi_callback_info info) {
  std::array<napi_value, N> args{};
  size_t count = N;
  check(napi_get_cb_info(env, info, &count, args.data(), nullptr, nullptr));
  if (count != N) throw WinError{ERROR_INVALID_PARAMETER};
  return args;
}

// JS gives Node's own PipeWrap the parent fd. Both ends of an IPC pipe are duplex.
napi_value pipes(napi_env env, napi_callback_info info) {
  try {
    auto args = arguments<1>(env, info);
    bool overlapped;
    check(napi_get_value_bool(env, args[0], &overlapped));
    uv_file fds[2];
    int error = uv_pipe(fds, UV_NONBLOCK_PIPE | UV_WRITABLE_PIPE,
                        UV_READABLE_PIPE | (overlapped ? UV_NONBLOCK_PIPE : 0));
    if (error) return number(env, error);
    napi_value result;
    check(napi_create_array_with_length(env, 2, &result));
    check(napi_set_element(env, result, 0, number(env, fds[0])));
    check(napi_set_element(env, result, 1, number(env, fds[1])));
    return result;
  } catch (WinError e) { return number(env, uv_translate_sys_error(e.code)); }
}

struct Attributes {
  std::vector<BYTE> storage;
  LPPROC_THREAD_ATTRIBUTE_LIST list = nullptr;
  ~Attributes() { if (list) DeleteProcThreadAttributeList(list); }
  void inherit(std::vector<HANDLE>& handles) {
    SIZE_T size = 0;
    InitializeProcThreadAttributeList(nullptr, 1, 0, &size);
    storage.resize(size);
    auto attrs = reinterpret_cast<LPPROC_THREAD_ATTRIBUTE_LIST>(storage.data());
    if (!InitializeProcThreadAttributeList(attrs, 1, 0, &size)) throw WinError{GetLastError()};
    list = attrs;
    if (!UpdateProcThreadAttribute(list, 0, PROC_THREAD_ATTRIBUTE_HANDLE_LIST, handles.data(),
                                   handles.size() * sizeof(HANDLE), nullptr, nullptr)) throw WinError{GetLastError()};
  }
};

// STARTUPINFO's CRT table carries extra descriptors such as NODE_CHANNEL_FD.
// Limit inheritance to the duplicated descriptors of this particular spawn.
napi_value launch(napi_env env, napi_callback_info info) {
  try {
    auto args = arguments<6>(env, info);
    auto file = wide(env, args[0]), line = wide(env, args[1]), cwd = wide(env, args[2]), block = wide(env, args[3]);
    bool hide;
    check(napi_get_value_bool(env, args[5], &hide));
    uint32_t count;
    check(napi_get_array_length(env, args[4], &count));
    if (count < 3 || count > (MAXWORD - sizeof(int)) / (sizeof(HANDLE) + 1)) throw WinError{ERROR_INVALID_PARAMETER};
    std::vector<Handle> copies(count);
    std::vector<HANDLE> inherited;
    std::vector<BYTE> table(sizeof(int) + count * (1 + sizeof(HANDLE)));
    memcpy(table.data(), &count, sizeof(count));
    for (uint32_t n = 0; n < count; ++n) {
      napi_value fdValue;
      int32_t fd;
      check(napi_get_element(env, args[4], n, &fdValue));
      check(napi_get_value_int32(env, fdValue, &fd));
      HANDLE& h = copies[n].value;
      if (fd >= 0) {
        HANDLE original = uv_get_osfhandle(fd);
        if (!original || original == INVALID_HANDLE_VALUE || original == reinterpret_cast<HANDLE>(-2)) {
          if (fd > 2) throw WinError{ERROR_INVALID_HANDLE};
          fd = -1;
        } else if (!DuplicateHandle(GetCurrentProcess(), original, GetCurrentProcess(), &h, 0, TRUE, DUPLICATE_SAME_ACCESS)) throw WinError{GetLastError()};
      }
      if (fd < 0 && n < 3) {
        SECURITY_ATTRIBUTES sa{sizeof(sa), nullptr, TRUE};
        h = CreateFileW(L"NUL", n ? GENERIC_WRITE : GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE, &sa, OPEN_EXISTING, 0, nullptr);
        if (h == INVALID_HANDLE_VALUE) throw WinError{GetLastError()};
      }
      HANDLE descriptor = INVALID_HANDLE_VALUE;
      if (h) {
        descriptor = h;
        inherited.push_back(h);
        auto type = GetFileType(h);
        table[sizeof(int) + n] = 1 | (type == FILE_TYPE_PIPE ? 8 : type == FILE_TYPE_CHAR ? 64 : 0);
      }
      memcpy(table.data() + sizeof(int) + count + n * sizeof(HANDLE), &descriptor, sizeof(descriptor));
    }
    Attributes attributes;
    attributes.inherit(inherited);
    STARTUPINFOEXW startup{};
    startup.StartupInfo.cb = sizeof(startup);
    startup.StartupInfo.dwFlags = STARTF_USESTDHANDLES | STARTF_USESHOWWINDOW;
    startup.StartupInfo.wShowWindow = hide ? SW_HIDE : SW_SHOWDEFAULT;
    startup.StartupInfo.hStdInput = copies[0].value;
    startup.StartupInfo.hStdOutput = copies[1].value;
    startup.StartupInfo.hStdError = copies[2].value;
    startup.StartupInfo.cbReserved2 = static_cast<WORD>(table.size());
    startup.StartupInfo.lpReserved2 = table.data();
    startup.lpAttributeList = attributes.list;
    PROCESS_INFORMATION pi{};
    const DWORD flags = EXTENDED_STARTUPINFO_PRESENT | CREATE_UNICODE_ENVIRONMENT | CREATE_BREAKAWAY_FROM_JOB | CREATE_NEW_PROCESS_GROUP | DETACHED_PROCESS;
    if (!CreateProcessW(file.c_str(), &line[0], nullptr, nullptr, TRUE, flags, &block[0], cwd.c_str(), &startup.StartupInfo, &pi))
      throw WinError{GetLastError()};
    CloseHandle(pi.hThread);
    auto child = std::make_unique<Handle>();
    child->value = pi.hProcess;
    napi_value handle, result;
    check(napi_create_external(env, child.get(), [](napi_env, void* ptr, void*) { delete static_cast<Handle*>(ptr); }, nullptr, &handle));
    child.release();  // The external now owns the process handle.
    check(napi_create_object(env, &result));
    check(napi_set_named_property(env, result, "pid", number(env, pi.dwProcessId)));
    check(napi_set_named_property(env, result, "handle", handle));
    return result;
  } catch (WinError e) { return number(env, uv_translate_sys_error(e.code)); }
}

// The JS timer checks without blocking and can be unreferenced like a native process handle.
napi_value pollExit(napi_env env, napi_callback_info info) {
  try {
    auto args = arguments<1>(env, info);
    Handle* child;
    check(napi_get_value_external(env, args[0], reinterpret_cast<void**>(&child)));
    if (!child->value) return nullptr;
    if (WaitForSingleObject(child->value, 0) == WAIT_TIMEOUT) return nullptr;
    DWORD code = 1;
    GetExitCodeProcess(child->value, &code);
    CloseHandle(child->value);
    child->value = nullptr;
    return number(env, code);
  } catch (WinError e) { return number(env, uv_translate_sys_error(e.code)); }
}

napi_value init(napi_env env, napi_value exports) {
  napi_property_descriptor methods[] = {
    {"pipe", nullptr, pipes}, {"launch", nullptr, launch}, {"pollExit", nullptr, pollExit}
  };
  napi_define_properties(env, exports, 3, methods);
  return exports;
}

// Resolve Node imports from the loaded runtime even when the executable has been renamed.
FARPROC WINAPI loadNodeImage(unsigned event, DelayLoadInfo* info) {
  if (event != dliNotePreLoadLibrary || std::strcmp(info->szDll, "node.exe") != 0) return nullptr;
  HMODULE module = GetModuleHandleW(L"libnode.dll");
  return reinterpret_cast<FARPROC>(module ? module : GetModuleHandleW(nullptr));
}
}

decltype(__pfnDliNotifyHook2) __pfnDliNotifyHook2 = loadNodeImage;
NAPI_MODULE(NODE_GYP_MODULE_NAME, init)
