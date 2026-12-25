// Small plugins for the tests. Some of them behave as badly as a real one could.
#include <clap/clap.h>

#include <array>
#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <limits>
#include <numbers>
#include <string>
#include <thread>
#include <vector>

namespace {

constexpr std::uint32_t kLate = 1000;

const char* const kEffect[] = {CLAP_PLUGIN_FEATURE_AUDIO_EFFECT, nullptr};
const char* const kInstrument[] = {CLAP_PLUGIN_FEATURE_INSTRUMENT, nullptr};

constexpr clap_plugin_descriptor describe(const char* id, const char* name, const char* const* features) {
    return {CLAP_VERSION_INIT, id, name, "Musica", "", "", "", "1.0", "", features};
}

const std::array<clap_plugin_descriptor, 9> kAll = {
    describe("musica.gain", "Test Gain", kEffect),     // Level: 0 to 2; Mode: 0 to 3 in steps, 1 turns the sound over
    describe("musica.sine", "Test Sine", kInstrument), // plays sines, as loud as Level says
    describe("musica.late", "Test Late", kEffect),     // changes nothing, but 1000 samples late
    describe("musica.crash", "Test Crash", kEffect),   // crashes after half a second
    describe("musica.hang", "Test Hang", kEffect),     // hangs after half a second
    describe("musica.broken", "Test Broken", kEffect), // sends what is not a number
    describe("musica.refuse", "Test Refuse", kEffect), // does not start
    describe("musica.bomb", "Test Bomb", kEffect),     // crashes while it starts
    describe("musica.latesine", "Test Late Sine", kInstrument), // like Test Sine, 1000 samples late
};

struct State {
    std::string id;
    double rate = 48000, level = 1, mode = 0;
    std::array<double, 128> loud{}, angle{};
    std::vector<float> line = std::vector<float>(size_t(kLate) * 2);
    size_t place = 0;
    std::int64_t done = 0;
    bool sine() const { return id == "musica.sine" || id == "musica.latesine"; }
    bool late() const { return id == "musica.late" || id == "musica.latesine"; }
};

State& of(const clap_plugin* plugin) { return *static_cast<State*>(plugin->plugin_data); }

const clap_plugin_params kParams = {
    [](const clap_plugin*) { return 3U; },
    [](const clap_plugin*, std::uint32_t i, clap_param_info* info) {
        *info = {};
        info->id = 100 + i;
        info->flags = i == 0   ? CLAP_PARAM_IS_AUTOMATABLE
                      : i == 1 ? CLAP_PARAM_IS_AUTOMATABLE | CLAP_PARAM_IS_STEPPED
                               : CLAP_PARAM_IS_HIDDEN;
        std::snprintf(info->name, sizeof(info->name), "%s", i == 0 ? "Level" : i == 1 ? "Mode" : "Secret");
        info->max_value = i == 1 ? 3 : 2;
        info->default_value = i == 1 ? 0 : 1;
        return true;
    },
    [](const clap_plugin* plugin, clap_id id, double* out) {
        *out = id == 101 ? of(plugin).mode : of(plugin).level;
        return true;
    },
    [](const clap_plugin*, clap_id, double, char*, std::uint32_t) { return false; },
    [](const clap_plugin*, clap_id, const char*, double*) { return false; },
    [](const clap_plugin*, const clap_input_events*, const clap_output_events*) {},
};

const clap_plugin_audio_ports kAudio = {
    [](const clap_plugin* plugin, bool input) { return input && of(plugin).sine() ? 0U : 1U; },
    [](const clap_plugin*, std::uint32_t, bool, clap_audio_port_info* info) {
        *info = {};
        info->channel_count = 2;
        info->port_type = CLAP_PORT_STEREO;
        info->in_place_pair = CLAP_INVALID_ID;
        return true;
    },
};

const clap_plugin_note_ports kNotes = {
    [](const clap_plugin* plugin, bool input) { return input && of(plugin).sine() ? 1U : 0U; },
    [](const clap_plugin* plugin, std::uint32_t, bool, clap_note_port_info* info) {
        *info = {};
        info->supported_dialects = of(plugin).late() ? CLAP_NOTE_DIALECT_MIDI : CLAP_NOTE_DIALECT_CLAP;
        return true;
    },
};

const clap_plugin_latency kLatency = {[](const clap_plugin* plugin) { return of(plugin).late() ? kLate : 0U; }};

void crash() {
    volatile int* nowhere = nullptr;
    *nowhere = 1; // NOLINT
}

void hear(State& s, const clap_event_header* event) {
    if (event->type == CLAP_EVENT_PARAM_VALUE) {
        const auto* p = reinterpret_cast<const clap_event_param_value*>(event);
        (p->param_id == 101 ? s.mode : s.level) = p->value;
    } else if (event->type == CLAP_EVENT_NOTE_ON || event->type == CLAP_EVENT_NOTE_OFF) {
        const auto* n = reinterpret_cast<const clap_event_note*>(event);
        s.loud[size_t(n->key)] = event->type == CLAP_EVENT_NOTE_ON ? n->velocity : 0;
        s.angle[size_t(n->key)] = 0;
    } else if (event->type == CLAP_EVENT_MIDI) {
        const auto* m = reinterpret_cast<const clap_event_midi*>(event);
        s.loud[m->data[1]] = (m->data[0] & 0xF0) == 0x90 ? m->data[2] / 127.0 : 0;
        s.angle[m->data[1]] = 0;
    }
}

clap_process_status process(const clap_plugin* plugin, const clap_process* now) {
    auto& s = of(plugin);
    std::uint32_t next = 0;
    const auto count = now->in_events->size(now->in_events);
    for (std::uint32_t i = 0; i < now->frames_count; ++i) {
        for (; next < count && now->in_events->get(now->in_events, next)->time <= i; ++next)
            hear(s, now->in_events->get(now->in_events, next));
        for (size_t side = 0; side < 2; ++side) {
            float x = s.sine() ? 0 : now->audio_inputs[0].data32[side][i];
            if (s.sine())
                for (size_t key = 0; key < 128; ++key)
                    if (s.loud[key] > 0) x += float(std::sin(s.angle[key]) * s.loud[key] * s.level * 0.1);
            if (s.id == "musica.gain") x *= float(s.level * (s.mode == 1 ? -1 : 1));
            if (s.id == "musica.broken") x = std::numeric_limits<float>::quiet_NaN();
            if (s.late()) std::swap(x, s.line[(s.place * 2) + side]);
            now->audio_outputs[0].data32[side][i] = x;
        }
        if (s.late()) s.place = (s.place + 1) % kLate;
        for (size_t key = 0; key < 128; ++key)
            if (s.loud[key] > 0)
                s.angle[key] += 2 * std::numbers::pi * 440 * std::pow(2, (double(key) - 69) / 12) / s.rate;
    }
    s.done += now->frames_count;
    if (double(s.done) > s.rate / 2) {
        if (s.id == "musica.crash") crash();
        while (s.id == "musica.hang") std::this_thread::sleep_for(std::chrono::seconds(1));
    }
    return CLAP_PROCESS_CONTINUE;
}

const clap_plugin* create(const clap_plugin_factory*, const clap_host*, const char* id) {
    for (const auto& one : kAll) {
        if (std::strcmp(one.id, id) != 0) continue;
        auto* state = new State;
        state->id = id;
        std::printf("Plugins like to talk.\n");
        std::fflush(stdout);
        return new clap_plugin{
            &one,
            state,
            [](const clap_plugin* plugin) {
                if (of(plugin).id == "musica.bomb") crash();
                return of(plugin).id != "musica.refuse";
            },
            [](const clap_plugin* plugin) {
                delete &of(plugin);
                delete plugin;
            },
            [](const clap_plugin* plugin, double rate, std::uint32_t, std::uint32_t) {
                of(plugin).rate = rate;
                return true;
            },
            [](const clap_plugin*) {},
            [](const clap_plugin*) { return true; },
            [](const clap_plugin*) {},
            [](const clap_plugin* plugin) {
                auto& s = of(plugin);
                s.loud.fill(0);
                std::fill(s.line.begin(), s.line.end(), 0.0F);
                s.place = 0;
            },
            process,
            [](const clap_plugin*, const char* what) -> const void* {
                if (std::strcmp(what, CLAP_EXT_PARAMS) == 0) return &kParams;
                if (std::strcmp(what, CLAP_EXT_AUDIO_PORTS) == 0) return &kAudio;
                if (std::strcmp(what, CLAP_EXT_NOTE_PORTS) == 0) return &kNotes;
                if (std::strcmp(what, CLAP_EXT_LATENCY) == 0) return &kLatency;
                return nullptr;
            },
            [](const clap_plugin*) {},
        };
    }
    return nullptr;
}

const clap_plugin_factory kFactory = {
    [](const clap_plugin_factory*) { return std::uint32_t(kAll.size()); },
    [](const clap_plugin_factory*, std::uint32_t i) { return &kAll[i]; },
    create,
};

} // namespace

extern "C" CLAP_EXPORT const clap_plugin_entry clap_entry = {
    CLAP_VERSION_INIT,
    [](const char*) { return true; },
    []() {},
    [](const char* id) -> const void* { return std::strcmp(id, CLAP_PLUGIN_FACTORY_ID) == 0 ? &kFactory : nullptr; },
};
