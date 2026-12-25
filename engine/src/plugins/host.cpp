// musica-plugin-host: runs one CLAP plugin for musica-engine, or lists the plugins in a file. This is
// the only program of Musica that loads code from someone else.
#include <clap/clap.h>

#include <atomic>
#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <filesystem>
#include <iostream>
#include <map>
#include <nlohmann/json.hpp>
#include <stdexcept>
#include <string>
#include <thread>
#include <vector>

#include "plugins/link.h"

#ifdef _WIN32
#define NOMINMAX
#include <fcntl.h>
#include <io.h>
#include <windows.h>
#else
#include <dlfcn.h>
#include <unistd.h>
#ifdef __linux__
#include <csignal>
#include <sys/prctl.h>
#endif
#endif
#if defined(__SSE__) || defined(_M_X64)
#include <xmmintrin.h>
#endif

namespace {

using namespace musica::plugins;
namespace fs = std::filesystem;

constexpr std::uint32_t kMostPlugins = 256, kMostParams = 5000, kMostPorts = 64, kMostChannels = 64;

std::atomic<bool> wanted = false; // the plugin asked for on_main_thread
std::thread::id mainThread;
std::atomic<std::thread::id> soundThread;

// What a plugin may ask of Musica. There are no windows and no saved states.
const clap_host_thread_check kThreads = {
    [](const clap_host*) { return std::this_thread::get_id() == mainThread; },
    [](const clap_host*) { return std::this_thread::get_id() == soundThread.load(); }};
const clap_host_log kLog = {[](const clap_host*, clap_log_severity, const char*) {}};
const clap_host_params kParams = {[](const clap_host*, clap_param_rescan_flags) {},
                                  [](const clap_host*, clap_id, clap_param_clear_flags) {}, [](const clap_host*) {}};
const clap_host_latency kLatency = {[](const clap_host*) {}};
const clap_host_state kState = {[](const clap_host*) {}};
const clap_host_tail kTail = {[](const clap_host*) {}};
const clap_host_audio_ports kAudio = {[](const clap_host*, std::uint32_t) { return false; },
                                      [](const clap_host*, std::uint32_t) {}};
const clap_host_note_ports kNotes = {
    [](const clap_host*) { return std::uint32_t(CLAP_NOTE_DIALECT_CLAP | CLAP_NOTE_DIALECT_MIDI); },
    [](const clap_host*, std::uint32_t) {}};

const void* extension(const clap_host*, const char* id) {
    const std::map<std::string, const void*> all = {
        {CLAP_EXT_THREAD_CHECK, &kThreads}, {CLAP_EXT_LOG, &kLog},          {CLAP_EXT_PARAMS, &kParams},
        {CLAP_EXT_LATENCY, &kLatency},      {CLAP_EXT_STATE, &kState},      {CLAP_EXT_TAIL, &kTail},
        {CLAP_EXT_AUDIO_PORTS, &kAudio},    {CLAP_EXT_NOTE_PORTS, &kNotes},
    };
    const auto found = all.find(id);
    return found == all.end() ? nullptr : found->second;
}

const clap_host kHost = {CLAP_VERSION_INIT,
                         nullptr,
                         "Musica",
                         "Musica",
                         "",
                         "1.0.0",
                         extension,
                         [](const clap_host*) {},
                         [](const clap_host*) {},
                         [](const clap_host*) { wanted = true; }};

fs::path path(const std::string& name) { return {std::u8string(name.begin(), name.end())}; }
std::string text(const char* from) { return from ? from : ""; }

// A file with plugins. It stays open until the program ends, because some plugins cannot be
// closed safely.
class File {
public:
    explicit File(const std::string& name) {
        const auto file = path(name);
        if (!file.is_absolute()) throw std::runtime_error("the file needs a full name");
#ifdef _WIN32
        auto* library = LoadLibraryExW(file.c_str(), nullptr, LOAD_WITH_ALTERED_SEARCH_PATH);
        const auto* entry =
            library ? reinterpret_cast<const clap_plugin_entry*>(GetProcAddress(library, "clap_entry")) : nullptr;
#else
        const auto inside =
            fs::is_directory(file) ? file / "Contents" / "MacOS" / file.stem() : file; // a bundle on a Mac
        auto* library = dlopen(inside.c_str(), RTLD_NOW | RTLD_LOCAL);
        const auto* entry = library ? static_cast<const clap_plugin_entry*>(dlsym(library, "clap_entry")) : nullptr;
#endif
        if (!library)
            throw std::runtime_error("its file cannot be opened. It may be made for another kind of computer");
        if (!entry || !clap_version_is_compatible(entry->clap_version))
            throw std::runtime_error("its file is not a CLAP plugin that Musica knows");
        if (!entry->init(name.c_str())) throw std::runtime_error("its file does not start");
        factory_ = static_cast<const clap_plugin_factory*>(entry->get_factory(CLAP_PLUGIN_FACTORY_ID));
        if (!factory_) throw std::runtime_error("its file has no plugins");
    }

    std::vector<const clap_plugin_descriptor*> list() const {
        std::vector<const clap_plugin_descriptor*> out;
        for (std::uint32_t i = 0; i < std::min(factory_->get_plugin_count(factory_), kMostPlugins); ++i)
            if (const auto* one = factory_->get_plugin_descriptor(factory_, i); one && one->id && one->name)
                out.push_back(one);
        return out;
    }

    const clap_plugin* make(const char* id) const {
        const auto* plugin = factory_->create_plugin(factory_, &kHost, id);
        if (!plugin) throw std::runtime_error("it is not in its file any more");
        if (!plugin->init(plugin)) throw std::runtime_error("it does not start");
        return plugin;
    }

private:
    const clap_plugin_factory* factory_ = nullptr;
};

template <typename T> const T* ask(const clap_plugin* plugin, const char* id) {
    return static_cast<const T*>(plugin->get_extension(plugin, id));
}

// The channels of each input or output.
std::vector<std::uint32_t> ports(const clap_plugin* plugin, bool input) {
    std::vector<std::uint32_t> out;
    const auto* all = ask<clap_plugin_audio_ports>(plugin, CLAP_EXT_AUDIO_PORTS);
    if (!all) return out;
    for (std::uint32_t i = 0; i < std::min(all->count(plugin, input), kMostPorts); ++i) {
        clap_audio_port_info info{};
        if (!all->get(plugin, i, input, &info) || info.channel_count > kMostChannels)
            throw std::runtime_error("its sound inputs and outputs are not clear");
        out.push_back(info.channel_count);
    }
    return out;
}

std::uint32_t notes(const clap_plugin* plugin) {
    const auto* all = ask<clap_plugin_note_ports>(plugin, CLAP_EXT_NOTE_PORTS);
    clap_note_port_info info{};
    if (!all || all->count(plugin, true) == 0 || !all->get(plugin, 0, true, &info)) return 0;
    return info.supported_dialects;
}

std::vector<clap_param_info> params(const clap_plugin* plugin) {
    std::vector<clap_param_info> out;
    const auto* all = ask<clap_plugin_params>(plugin, CLAP_EXT_PARAMS);
    if (!all) return out;
    for (std::uint32_t i = 0; i < std::min(all->count(plugin), kMostParams); ++i) {
        clap_param_info info{};
        if (!all->get_info(plugin, i, &info)) continue;
        info.name[sizeof(info.name) - 1] = 0;
        info.module[sizeof(info.module) - 1] = 0;
        const bool usable =
            std::isfinite(info.min_value) && std::isfinite(info.max_value) && info.max_value > info.min_value;
        if (usable && !(info.flags & (CLAP_PARAM_IS_HIDDEN | CLAP_PARAM_IS_READONLY))) out.push_back(info);
    }
    return out;
}

// ---- Listing ----

// With an id, it starts that plugin and tells what it can do. One that crashes does not keep the
// others in the same file from being listed.
int list(const std::string& name, const std::string& id, std::FILE* out) {
    auto found = nlohmann::json::array();
    const File file(name);
    for (const auto* one : file.list()) {
        if (!id.empty() && id != one->id) continue;
        nlohmann::json item = {{"id", text(one->id)},
                               {"name", text(one->name)},
                               {"vendor", text(one->vendor)},
                               {"version", text(one->version)}};
        if (!id.empty()) {
            const auto* plugin = file.make(one->id);
            const auto in = ports(plugin, true), to = ports(plugin, false);
            item["effect"] = !in.empty() && in[0] > 0 && !to.empty() && to[0] > 0;
            item["instrument"] = notes(plugin) != 0 && !to.empty() && to[0] > 0;
            item["params"] = nlohmann::json::array();
            for (const auto& info : params(plugin))
                item["params"].push_back({{"id", info.id},
                                          {"name", info.name},
                                          {"group", info.module},
                                          {"low", info.min_value},
                                          {"high", info.max_value},
                                          {"usual", info.default_value},
                                          {"steps", (info.flags & CLAP_PARAM_IS_STEPPED) != 0}});
        }
        found.push_back(std::move(item));
    }
    const auto said = found.dump(-1, ' ', false, nlohmann::json::error_handler_t::replace);
    std::fwrite(said.data(), 1, said.size(), out);
    std::fflush(out);
    return 0;
}

// ---- Running ----

// The sound of all inputs or all outputs. Musica uses the first of them, and the rest stay silent.
class Sound {
public:
    explicit Sound(const std::vector<std::uint32_t>& ports) {
        size_t channels = 0;
        for (const auto count : ports) channels += count;
        data_.resize(channels * kFrames);
        places_.reserve(channels);
        for (const auto count : ports) {
            const size_t first = places_.size();
            for (std::uint32_t i = 0; i < count; ++i) places_.push_back(data_.data() + (places_.size() * kFrames));
            all_.push_back({count ? places_.data() + first : nullptr, nullptr, count, 0, 0});
        }
    }
    void clear() { std::fill(data_.begin(), data_.end(), 0.0F); }
    std::vector<clap_audio_buffer>& all() { return all_; }

private:
    std::vector<float> data_;
    std::vector<float*> places_;
    std::vector<clap_audio_buffer> all_;
};

union Any {
    clap_event_header header;
    clap_event_note note;
    clap_event_midi midi;
    clap_event_param_value param;
};

class Runner {
public:
    explicit Runner(const Shared& shared)
        : file_(shared.file.data()),
          plugin_(file_.make(shared.id.data())),
          in_(ports(plugin_, true)),
          out_(ports(plugin_, false)),
          dialects_(notes(plugin_)) {
        const bool instrument = shared.instrument != 0;
        if (out_.all().empty() || out_.all()[0].channel_count == 0) throw std::runtime_error("it makes no sound");
        if (!instrument && (in_.all().empty() || in_.all()[0].channel_count == 0))
            throw std::runtime_error("it is an instrument, not an effect");
        if (instrument && !dialects_) throw std::runtime_error("it plays no notes. It may be an effect");
        for (const auto& info : params(plugin_)) limits_[info.id] = info;
        if (!plugin_->activate(plugin_, shared.rate, 1, kFrames)) throw std::runtime_error("it does not start");
        if (const auto* late = ask<clap_plugin_latency>(plugin_, CLAP_EXT_LATENCY)) latency_ = late->get(plugin_);
        events_.reserve(kMostEvents);
    }

    std::uint32_t latency() const { return latency_; }
    const clap_plugin* plugin() const { return plugin_; }

    bool start() { return plugin_->start_processing(plugin_); }
    void reset() { plugin_->reset(plugin_); }

    bool process(Shared& shared) {
        const auto frames = std::uint32_t(shared.frames);
        in_.clear();
        out_.clear();
        if (!in_.all().empty()) {
            auto& main = in_.all()[0];
            for (std::uint32_t i = 0; i < frames; ++i) {
                const float left = shared.sound[0][i], right = shared.sound[1][i];
                if (main.channel_count == 1) main.data32[0][i] = (left + right) / 2;
                if (main.channel_count >= 2) main.data32[0][i] = left, main.data32[1][i] = right;
            }
        }
        events_.clear();
        for (std::uint32_t i = 0; i < std::min(shared.count, std::uint32_t(kMostEvents)); ++i) add(shared.events[i]);
        const clap_input_events in = {&events_,
                                      [](const clap_input_events* list) { return std::uint32_t(of(list).size()); },
                                      [](const clap_input_events* list, std::uint32_t i) {
                                          return i < of(list).size() ? &of(list)[i].header : nullptr;
                                      }};
        const clap_output_events out = {nullptr,
                                        [](const clap_output_events*, const clap_event_header*) { return true; }};
        clap_process now{};
        now.steady_time = steady_;
        now.frames_count = frames;
        now.audio_inputs = in_.all().data();
        now.audio_outputs = out_.all().data();
        now.audio_inputs_count = std::uint32_t(in_.all().size());
        now.audio_outputs_count = std::uint32_t(out_.all().size());
        now.in_events = &in;
        now.out_events = &out;
        steady_ += frames;
        if (plugin_->process(plugin_, &now) == CLAP_PROCESS_ERROR) return false;
        const auto& main = out_.all()[0];
        std::copy_n(main.data32[0], frames, shared.sound[0].begin());
        std::copy_n(main.data32[main.channel_count >= 2 ? 1 : 0], frames, shared.sound[1].begin());
        return true;
    }

private:
    static const std::vector<Any>& of(const clap_input_events* list) {
        return *static_cast<const std::vector<Any>*>(list->ctx);
    }

    void add(const Event& from) {
        Any event{};
        const auto header = [&](size_t size, int type) {
            return clap_event_header{std::uint32_t(size), std::uint32_t(from.at), CLAP_CORE_EVENT_SPACE_ID,
                                     std::uint16_t(type), 0};
        };
        if (from.what == What::param) {
            const auto found = limits_.find(from.param);
            if (found == limits_.end()) return;
            const auto& info = found->second;
            event.param.header = header(sizeof(event.param), CLAP_EVENT_PARAM_VALUE);
            event.param.param_id = from.param;
            event.param.cookie = info.cookie;
            event.param.note_id = -1;
            event.param.port_index = event.param.channel = event.param.key = -1;
            event.param.value = std::clamp(from.value, info.min_value, info.max_value);
            if (info.flags & CLAP_PARAM_IS_STEPPED) event.param.value = std::round(event.param.value);
        } else if (dialects_ & CLAP_NOTE_DIALECT_CLAP) {
            const bool on = from.what == What::noteOn;
            event.note.header = header(sizeof(event.note), on ? CLAP_EVENT_NOTE_ON : CLAP_EVENT_NOTE_OFF);
            event.note.note_id = -1;
            event.note.key = std::int16_t(from.key);
            event.note.velocity = from.value;
        } else if (dialects_ & (CLAP_NOTE_DIALECT_MIDI | CLAP_NOTE_DIALECT_MIDI_MPE)) {
            const bool on = from.what == What::noteOn;
            event.midi.header = header(sizeof(event.midi), CLAP_EVENT_MIDI);
            event.midi.data[0] = on ? 0x90 : 0x80;
            event.midi.data[1] = std::uint8_t(from.key);
            event.midi.data[2] = std::uint8_t(std::lround(from.value * 127));
        } else {
            return;
        }
        events_.push_back(event);
    }

    File file_;
    const clap_plugin* plugin_;
    Sound in_, out_;
    std::uint32_t dialects_;
    std::map<clap_id, clap_param_info> limits_;
    std::vector<Any> events_;
    std::uint32_t latency_ = 0;
    std::int64_t steady_ = 0;
};

void failed(Shared& shared, const char* why) {
    std::snprintf(shared.text.data(), shared.text.size(), "%s", why);
    shared.state = State::failed;
}

// Ends the program at once. Plugins are not asked to clean up: Musica saves nothing of them, and
// this is where many of them crash.
[[noreturn]] void leave(int code) { std::_Exit(code); }

int serve(const Parent& musica) {
    auto& shared = musica.shared();
    std::unique_ptr<Runner> runner;
    try {
        runner = std::make_unique<Runner>(shared);
        shared.latency = runner->latency();
    } catch (const std::exception& error) {
        failed(shared, error.what());
        musica.answer();
        leave(1);
    }
    std::thread sound([&] {
        soundThread = std::this_thread::get_id();
#if defined(__SSE__) || defined(_M_X64)
        _mm_setcsr(_mm_getcsr() | 0x8040); // numbers close to 0 are 0, which is much faster
#endif
        if (runner->start()) shared.state = State::ready;
        else failed(shared, "it does not start");
        musica.answer();
        while (musica.wait()) {
            if (shared.command == Command::reset) runner->reset();
            else if (shared.command != Command::process) break;
            else if (!runner->process(shared)) failed(shared, "it reported a mistake");
            musica.answer();
        }
        leave(0);
    });
    // Plugins expect a main thread that is there for them.
#ifndef _WIN32
    const auto musica_ = getppid();
#endif
    for (;;) {
#ifdef _WIN32
        MsgWaitForMultipleObjects(0, nullptr, FALSE, 5, QS_ALLINPUT);
        for (MSG message; PeekMessageW(&message, nullptr, 0, 0, PM_REMOVE);) {
            TranslateMessage(&message);
            DispatchMessageW(&message);
        }
#else
        std::this_thread::sleep_for(std::chrono::milliseconds(5));
        if (getppid() != musica_) leave(0); // Musica is gone
#endif
        if (wanted.exchange(false)) runner->plugin()->on_main_thread(runner->plugin());
    }
}

// Whatever a plugin prints must not get between what this program says.
std::FILE* keepOutput() {
    std::fflush(stdout);
#ifdef _WIN32
    const int kept = _dup(1);
    if (std::FILE* none = nullptr; freopen_s(&none, "NUL", "w", stdout) != 0 || kept < 0) return nullptr;
    _setmode(kept, _O_BINARY);
    if (_fileno(stdout) != 1) _dup2(_fileno(stdout), 1);
    SetStdHandle(STD_OUTPUT_HANDLE, reinterpret_cast<HANDLE>(_get_osfhandle(1)));
    return _fdopen(kept, "wb");
#else
    const int kept = dup(1);
    if (!std::freopen("/dev/null", "w", stdout) || kept < 0) return nullptr;
    return fdopen(kept, "wb");
#endif
}

int run(const std::vector<std::string>& args) {
    mainThread = std::this_thread::get_id();
    if ((args.size() == 2 && args[0] == "list") || (args.size() == 3 && args[0] == "look")) {
        std::FILE* out = keepOutput();
        if (!out) throw std::runtime_error("nothing can be written");
        leave(list(args[1], args.size() == 3 ? args[2] : "", out));
    }
    if (args.size() == 4 && args[0] == "run") return serve(Parent(args[1].c_str(), args[2].c_str(), args[3].c_str()));
    std::cerr << "Usage: musica-plugin-host list <file.clap>        (used by the musica command)\n"
                 "       musica-plugin-host look <file.clap> <id>\n"
                 "It runs the file, which is a program from someone else.\n";
    return 2;
}

int guarded(const std::vector<std::string>& args) {
    try {
        return run(args);
    } catch (const std::exception& error) {
        std::cerr << error.what() << '\n';
        return 1;
    }
}

} // namespace

#ifdef _WIN32
int wmain(int count, wchar_t** values) {
    // No window asks the person about a crash.
    SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX | SEM_NOOPENFILEERRORBOX);
    _set_abort_behavior(0, _WRITE_ABORT_MSG | _CALL_REPORTFAULT);
    std::vector<std::string> args;
    for (int i = 1; i < count; ++i) {
        const auto one = fs::path(values[i]).u8string();
        args.emplace_back(one.begin(), one.end());
    }
    return guarded(args);
}
#else
int main(int count, char** values) {
#ifdef __linux__
    prctl(PR_SET_PDEATHSIG, SIGKILL); // ends together with Musica
#endif
    return guarded({values + 1, values + count});
}
#endif
