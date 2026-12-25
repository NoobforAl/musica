#include <fcntl.h>
#include <poll.h>
#include <signal.h>
#include <spawn.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/wait.h>
#include <unistd.h>

#include <array>
#include <atomic>
#include <cerrno>
#include <cstdlib>
#include <filesystem>
#include <new>
#include <stdexcept>
#include <string>

#ifdef __APPLE__
#include <mach-o/dyld.h>
#endif

#include "plugins/link.h"

extern char** environ;

namespace musica::plugins {

namespace {

// The numbers that the host sees.
constexpr int kMemory = 3, kSocket = 4;

class File {
public:
    File() = default;
    File(const File&) = delete;
    File& operator=(const File&) = delete;
    ~File() {
        if (number_ >= 0) close(number_);
    }
    // Out of the way of the numbers above, and closed in every other program.
    bool set(int number) {
        if (number < 0) return false;
        number_ = fcntl(number, F_DUPFD_CLOEXEC, 10);
        close(number);
        return number_ >= 0;
    }
    operator int() const { return number_; }

private:
    int number_ = -1;
};

// The host stands beside this program.
std::filesystem::path host() {
#ifdef __APPLE__
    std::array<char, 4096> path{};
    std::uint32_t size = path.size();
    if (_NSGetExecutablePath(path.data(), &size) != 0) return {};
    std::error_code ignored;
    return std::filesystem::canonical(path.data(), ignored).parent_path() / "musica-plugin-host";
#else
    std::error_code ignored;
    return std::filesystem::read_symlink("/proc/self/exe", ignored).parent_path() / "musica-plugin-host";
#endif
}

Shared* map(int file) {
    void* memory = mmap(nullptr, sizeof(Shared), PROT_READ | PROT_WRITE, MAP_SHARED, file, 0);
    return memory == MAP_FAILED ? nullptr : static_cast<Shared*>(memory);
}

// A signal is one byte. It also puts the memory in order for the other side.
void tell(int socket) {
    std::atomic_thread_fence(std::memory_order_seq_cst);
    const char byte = 1;
#ifdef MSG_NOSIGNAL
    constexpr int kFlags = MSG_NOSIGNAL;
#else
    constexpr int kFlags = 0;
#endif
    while (send(socket, &byte, 1, kFlags) < 0 && errno == EINTR) {
    }
}

Answer hear(int socket, int milliseconds) {
    using Clock = std::chrono::steady_clock;
    const auto until = Clock::now() + std::chrono::milliseconds(milliseconds);
    pollfd one{socket, POLLIN, 0};
    for (;;) {
        const int left = milliseconds < 0
                             ? -1
                             : int(std::max<std::int64_t>(
                                   0, std::chrono::ceil<std::chrono::milliseconds>(until - Clock::now()).count()));
        const int ready = poll(&one, 1, left);
        if (ready == 0) return Answer::late;
        if (ready < 0 && errno == EINTR) continue;
        if (ready < 0) return Answer::gone;
        char byte = 0;
        const auto got = recv(socket, &byte, 1, 0);
        if (got < 0 && errno == EINTR) continue;
        std::atomic_thread_fence(std::memory_order_seq_cst);
        return got == 1 ? Answer::yes : Answer::gone;
    }
}

} // namespace

struct Child::System {
    File file, socket;
    Shared* memory = nullptr;
    pid_t process = 0;
    ~System() {
        if (process > 0) {
            kill(-process, SIGKILL); // with everything that the plugin started
            kill(process, SIGKILL);
            while (waitpid(process, nullptr, 0) < 0 && errno == EINTR) {
            }
        }
        if (memory) munmap(memory, sizeof(Shared));
    }
};

Child::Child(void (*fill)(Shared&, const void*), const void* from) : system_(std::make_unique<System>()) {
    auto& s = *system_;
    const auto need = [](bool ok) {
        if (!ok) throw std::runtime_error("the program for plugins (musica-plugin-host) does not start");
    };
    static std::atomic<int> counter = 0;
    const std::string name = "/musica-" + std::to_string(getpid()) + "-" + std::to_string(++counter);
    const int memory = shm_open(name.c_str(), O_RDWR | O_CREAT | O_EXCL, 0600);
    shm_unlink(name.c_str()); // nobody else can find it
    need(s.file.set(memory) && ftruncate(s.file, sizeof(Shared)) == 0);
    s.memory = map(s.file);
    need(s.memory != nullptr); // filled with zeros
    fill(*s.memory, from);

    std::array<int, 2> pair{};
    need(socketpair(AF_UNIX, SOCK_STREAM, 0, pair.data()) == 0);
    File other;
    const bool both = s.socket.set(pair[0]);
    need(other.set(pair[1]) && both);
#ifdef SO_NOSIGPIPE
    const int on = 1;
    setsockopt(s.socket, SOL_SOCKET, SO_NOSIGPIPE, &on, sizeof(on));
#endif

    posix_spawn_file_actions_t files;
    posix_spawnattr_t how;
    posix_spawn_file_actions_init(&files);
    posix_spawnattr_init(&how);
    posix_spawn_file_actions_addopen(&files, 0, "/dev/null", O_RDONLY, 0);
    posix_spawn_file_actions_addopen(&files, 1, "/dev/null", O_WRONLY, 0);
    posix_spawn_file_actions_addopen(&files, 2, "/dev/null", O_WRONLY, 0);
    posix_spawn_file_actions_adddup2(&files, s.file, kMemory);
    posix_spawn_file_actions_adddup2(&files, other, kSocket);
    short flags = POSIX_SPAWN_SETPGROUP | POSIX_SPAWN_SETSIGDEF;
#ifdef __APPLE__
    flags |= POSIX_SPAWN_CLOEXEC_DEFAULT;
#elif defined(__GLIBC__) && __GLIBC_PREREQ(2, 34)
    posix_spawn_file_actions_addclosefrom_np(&files, kSocket + 1);
#endif
    sigset_t usual;
    sigemptyset(&usual);
    sigaddset(&usual, SIGPIPE);
    posix_spawnattr_setsigdefault(&how, &usual);
    posix_spawnattr_setpgroup(&how, 0); // Ctrl+C is not for the host
    posix_spawnattr_setflags(&how, flags);
    const std::string program = host().string();
    std::string word = "run", first = std::to_string(kMemory), second = std::to_string(kSocket);
    std::string path = program;
    std::array<char*, 6> args = {path.data(), word.data(), first.data(), second.data(), second.data(), nullptr};
    const int failed = posix_spawn(&s.process, program.c_str(), &files, &how, args.data(), environ);
    posix_spawn_file_actions_destroy(&files);
    posix_spawnattr_destroy(&how);
    if (failed) s.process = 0;
    need(!failed);
}

Child::~Child() = default;
Shared& Child::shared() const { return *system_->memory; }
void Child::ask() const { tell(system_->socket); }
Answer Child::wait(std::chrono::milliseconds longest) const { return hear(system_->socket, int(longest.count())); }

struct Parent::System {
    int socket = -1;
    Shared* memory = nullptr;
};

Parent::Parent(const char* memory, const char* first, const char*) : system_(std::make_unique<System>()) {
    system_->socket = std::atoi(first);
    system_->memory = map(std::atoi(memory));
    if (!system_->memory || system_->memory->layout != kLayout)
        throw std::runtime_error("this program is only for musica-engine");
    // What the plugin starts must not hold on to these.
    fcntl(std::atoi(memory), F_SETFD, FD_CLOEXEC);
    fcntl(system_->socket, F_SETFD, FD_CLOEXEC);
}

Parent::~Parent() = default;
Shared& Parent::shared() const { return *system_->memory; }
bool Parent::wait() const { return hear(system_->socket, -1) == Answer::yes; }
void Parent::answer() const { tell(system_->socket); }

} // namespace musica::plugins
