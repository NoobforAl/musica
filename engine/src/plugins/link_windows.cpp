#include <windows.h>

#include <array>
#include <cstdlib>
#include <filesystem>
#include <stdexcept>
#include <string>
#include <vector>

#include "plugins/link.h"

namespace musica::plugins {

namespace {

class Handle {
public:
    explicit Handle(HANDLE handle = nullptr) : handle_(handle) {}
    Handle(const Handle&) = delete;
    Handle& operator=(const Handle&) = delete;
    ~Handle() { set(nullptr); }
    void set(HANDLE handle) {
        if (handle_) CloseHandle(handle_);
        handle_ = handle;
    }
    operator HANDLE() const { return handle_; }

private:
    HANDLE handle_;
};

// The host stands beside this program.
std::wstring host() {
    std::wstring path(32768, L'\0');
    path.resize(GetModuleFileNameW(nullptr, path.data(), DWORD(path.size())));
    return (std::filesystem::path(path).parent_path() / L"musica-plugin-host.exe").wstring();
}

std::wstring number(HANDLE handle) { return std::to_wstring(reinterpret_cast<std::uintptr_t>(handle)); }

HANDLE handle(const char* text) { return reinterpret_cast<HANDLE>(std::uintptr_t(std::strtoull(text, nullptr, 10))); }

} // namespace

struct Child::System {
    Handle job, map, go, done, process;
    Shared* memory = nullptr;
    ~System() {
        if (process) {
            TerminateJobObject(job, 1);
            WaitForSingleObject(process, 5000);
        }
        if (memory) UnmapViewOfFile(memory);
    }
};

Child::Child(void (*fill)(Shared&, const void*), const void* from) : system_(std::make_unique<System>()) {
    auto& s = *system_;
    const auto need = [](bool ok) {
        if (!ok) throw std::runtime_error("the program for plugins (musica-plugin-host) does not start");
    };
    SECURITY_ATTRIBUTES open{sizeof(SECURITY_ATTRIBUTES), nullptr, TRUE};
    s.map.set(CreateFileMappingW(INVALID_HANDLE_VALUE, &open, PAGE_READWRITE, 0, sizeof(Shared), nullptr));
    s.go.set(CreateEventW(&open, FALSE, FALSE, nullptr));
    s.done.set(CreateEventW(&open, FALSE, FALSE, nullptr));
    s.job.set(CreateJobObjectW(nullptr, nullptr));
    need(s.map && s.go && s.done && s.job);
    s.memory = static_cast<Shared*>(MapViewOfFile(s.map, FILE_MAP_ALL_ACCESS, 0, 0, sizeof(Shared)));
    need(s.memory != nullptr); // Windows fills it with zeros
    fill(*s.memory, from);

    // Everything in the job ends when Musica does, whatever happens.
    JOBOBJECT_EXTENDED_LIMIT_INFORMATION limits{};
    limits.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE;
    need(SetInformationJobObject(s.job, JobObjectExtendedLimitInformation, &limits, sizeof(limits)) != 0);

    // Only these three are given to the host, and nothing else that Musica has open.
    std::array<HANDLE, 3> given = {s.map, s.go, s.done};
    SIZE_T size = 0;
    InitializeProcThreadAttributeList(nullptr, 1, 0, &size);
    std::vector<char> room(size);
    auto* list = reinterpret_cast<LPPROC_THREAD_ATTRIBUTE_LIST>(room.data());
    need(InitializeProcThreadAttributeList(list, 1, 0, &size) != 0);
    need(UpdateProcThreadAttribute(list, 0, PROC_THREAD_ATTRIBUTE_HANDLE_LIST, static_cast<void*>(given.data()),
                                   sizeof(given), nullptr, nullptr) != 0);

    const std::wstring program = host();
    std::wstring line = L"\"" + program + L"\" run " + number(s.map) + L" " + number(s.go) + L" " + number(s.done);
    STARTUPINFOEXW start{};
    start.StartupInfo.cb = sizeof(start);
    start.StartupInfo.dwFlags = STARTF_USESTDHANDLES; // none
    start.lpAttributeList = list;
    PROCESS_INFORMATION made{};
    const BOOL started =
        CreateProcessW(program.c_str(), line.data(), nullptr, nullptr, TRUE,
                       EXTENDED_STARTUPINFO_PRESENT | CREATE_NO_WINDOW | CREATE_SUSPENDED, nullptr,
                       std::filesystem::path(program).parent_path().c_str(), &start.StartupInfo, &made);
    DeleteProcThreadAttributeList(list);
    need(started != 0);
    const Handle thread(made.hThread);
    s.process.set(made.hProcess);
    if (!AssignProcessToJobObject(s.job, s.process)) {
        TerminateProcess(s.process, 1);
        need(false);
    }
    ResumeThread(thread);
}

Child::~Child() = default;
Shared& Child::shared() const { return *system_->memory; }
void Child::ask() const { SetEvent(system_->go); }

Answer Child::wait(std::chrono::milliseconds longest) const {
    const std::array<HANDLE, 2> both = {system_->done, system_->process};
    switch (WaitForMultipleObjects(DWORD(both.size()), both.data(), FALSE, DWORD(longest.count()))) {
        case WAIT_OBJECT_0:
            return Answer::yes;
        case WAIT_TIMEOUT:
            return Answer::late;
        default:
            return Answer::gone;
    }
}

struct Parent::System {
    Handle map, go, done;
    Shared* memory = nullptr;
};

Parent::Parent(const char* memory, const char* first, const char* second) : system_(std::make_unique<System>()) {
    auto& s = *system_;
    s.map.set(handle(memory));
    s.go.set(handle(first));
    s.done.set(handle(second));
    s.memory = static_cast<Shared*>(MapViewOfFile(s.map, FILE_MAP_ALL_ACCESS, 0, 0, sizeof(Shared)));
    if (!s.memory || s.memory->layout != kLayout) throw std::runtime_error("this program is only for musica-engine");
}

Parent::~Parent() = default;
Shared& Parent::shared() const { return *system_->memory; }
bool Parent::wait() const { return WaitForSingleObject(system_->go, INFINITE) == WAIT_OBJECT_0; }
void Parent::answer() const { SetEvent(system_->done); }

} // namespace musica::plugins
