#include "plan/plan.h"

#include <algorithm>
#include <cmath>
#include <map>
#include <nlohmann/json.hpp>
#include <stdexcept>
#include <tuple>

namespace musica::plan {

namespace {

constexpr Flicks kLongest = kPerSecond * 60 * 60 * 12;
constexpr size_t kMaxTracks = 256;
constexpr size_t kMaxNotes = 1'000'000;
constexpr size_t kMaxPoints = 200'000;
constexpr size_t kMaxFades = 8;
constexpr size_t kMaxWaves = 8;
constexpr size_t kMaxEffects = 16;
constexpr size_t kMaxParams = 64;   // of one plugin
constexpr double kMostEchoes = 120; // seconds of all delays together
constexpr size_t kMaxClips = 100'000;
constexpr float kMostTone = 24; // decibels

void need(bool ok, const char* what) {
    if (!ok) throw std::runtime_error(std::string("wrong plan: ") + what);
}

float number(const nlohmann::json& json, const char* name, float usual, float low, float high) {
    const auto value = json.value(name, usual);
    need(std::isfinite(value) && value >= low && value <= high, name);
    return value;
}

Room readRoom(const nlohmann::json& json) {
    return {number(json, "seconds", 0, 0, 10), number(json, "amount", 0, 0, 1)};
}

std::vector<Point> readPoints(const nlohmann::json& json, float low, float high) {
    need(json.size() <= kMaxPoints, "too many points");
    std::vector<Point> out;
    for (const auto& each : json) {
        const Point point{each.at("at"), number(each, "value", 1, low, high)};
        need(point.at >= (out.empty() ? 0 : out.back().at) && point.at <= kLongest, "points");
        out.push_back(point);
    }
    return out;
}

// Limits of internal/sound.
voices::Design readDesign(const nlohmann::json& json) {
    static const std::map<std::string, voices::Shape> kShapes = {{"sine", voices::Shape::sine},
                                                                 {"triangle", voices::Shape::triangle},
                                                                 {"saw", voices::Shape::saw},
                                                                 {"square", voices::Shape::square},
                                                                 {"noise", voices::Shape::noise}};
    voices::Design out;
    const auto& waves = json.at("waves");
    need(!waves.empty() && waves.size() <= kMaxWaves, "waves");
    for (const auto& each : waves) {
        const auto shape = kShapes.find(each.at("shape").get<std::string>());
        need(shape != kShapes.end(), "shape");
        const int octave = each.value("octave", 0);
        need(octave >= -4 && octave <= 4, "octave");
        out.waves.push_back({shape->second, number(each, "level", 1, 0, 1), octave, number(each, "detune", 0, 0, 100)});
    }
    out.attack = number(json, "attack", 0, 0, 10);
    out.decay = number(json, "decay", 0, 0, 60);
    out.sustain = number(json, "sustain", 1, 0, 1);
    out.release = number(json, "release", 0, 0, 10);
    const auto filter = [&](const char* name) -> std::optional<voices::Design::Filter> {
        if (!json.contains(name)) return {};
        return voices::Design::Filter{number(json[name], "hertz", 0, 20, 20000), number(json[name], "sharp", 0, 0, 1)};
    };
    out.lowpass = filter("lowpass");
    out.highpass = filter("highpass");
    if (json.contains("vibrato")) {
        out.vibratoHertz = number(json["vibrato"], "hertz", 0, 0.1F, 20);
        out.vibratoCents = number(json["vibrato"], "cents", 0, 0, 200);
    }
    return out;
}

// Limits of internal/sound.
Plugin readPlugin(const nlohmann::json& item) {
    Plugin out;
    out.name = item.at("name");
    out.file = item.at("file");
    out.id = item.at("id");
    need(!out.id.empty() && out.file.size() < 4096 && out.id.size() < 256, "plugin");
    need(out.file.find('\0') == std::string::npos && out.id.find('\0') == std::string::npos, "plugin");
    const auto params = item.value("params", nlohmann::json::array());
    need(params.size() <= kMaxParams, "too many settings of a plugin");
    constexpr float kMost = 1e30F; // the program of the plugin knows the real limits
    for (const auto& from : params) {
        Plugin::Param param;
        param.id = from.at("id");
        param.value = number(from, "value", 0, -kMost, kMost);
        if (from.contains("changes")) param.changes = readPoints(from["changes"], -kMost, kMost);
        out.params.push_back(std::move(param));
    }
    return out;
}

std::vector<Effect> readEffects(const nlohmann::json& json) {
    static const std::map<std::string, Kind> kKinds = {
        {"lowpass", Kind::lowpass},       {"highpass", Kind::highpass},     {"boost", Kind::boost},
        {"compressor", Kind::compressor}, {"distortion", Kind::distortion}, {"chorus", Kind::chorus},
        {"delay", Kind::delay},           {"plugin", Kind::plugin}};
    struct Limit {
        const char* name;
        float usual, low, high;
    };
    static constexpr std::array<Limit, kValues> kLimits = {{{"hertz", 1000, 20, 20000},
                                                            {"sharp", 0, 0, 1},
                                                            {"decibels", 0, -60, 24},
                                                            {"ratio", 1, 1, 20},
                                                            {"attack", 0, 0, 1},
                                                            {"release", 0, 0, 5},
                                                            {"gain", 0, 0, 24},
                                                            {"amount", 0, 0, 1},
                                                            {"seconds", 0.001F, 0.001F, 4},
                                                            {"feedback", 0, 0, 0.95F}}};
    need(json.size() <= kMaxEffects, "too many effects");
    std::vector<Effect> out;
    for (const auto& item : json) {
        const auto kind = kKinds.find(item.at("kind").get<std::string>());
        need(kind != kKinds.end(), "kind");
        Effect effect;
        effect.kind = kind->second;
        const auto values = item.value("values", nlohmann::json::object());
        for (size_t v = 0; v < kValues; ++v) {
            const auto& limit = kLimits[v];
            effect.values[v] = number(values, limit.name, limit.usual, limit.low, limit.high);
            if (item.contains("changes") && item["changes"].contains(limit.name))
                effect.changes[v] = readPoints(item["changes"][limit.name], limit.low, limit.high);
        }
        if (effect.kind == Kind::plugin) effect.plugin = readPlugin(item.at("plugin"));
        out.push_back(std::move(effect));
    }
    return out;
}

Track readTrack(const nlohmann::json& item, const nlohmann::json& json) {
    Track track;
    track.name = item.value("name", "");
    track.synth = item.value("synth", "");
    if (item.contains("design")) track.design = readDesign(item["design"]);
    track.sfz = item.value("sfz", "");
    if (json.contains("texts")) track.sfzText = json["texts"].value(track.sfz, "");
    track.sfzGain = number(item, "sfzGain", 1, 0, 100);
    track.gain = number(item, "gain", 1, 0, 10);
    track.pan = number(item, "pan", 0, -1, 1);
    track.bass = number(item, "bass", 0, -kMostTone, kMostTone);
    track.middle = number(item, "middle", 0, -kMostTone, kMostTone);
    track.treble = number(item, "treble", 0, -kMostTone, kMostTone);
    track.even = number(item, "even", 0, 0, 1);
    track.echo = number(item, "echo", 1, 0, 10);
    track.clip = item.value("clip", "");
    if (item.contains("room")) track.room = readRoom(item["room"]);
    if (item.contains("fades")) {
        need(item["fades"].size() <= kMaxFades, "too many fades");
        for (const auto& each : item["fades"]) track.fades.push_back(readPoints(each, 0, 1));
    }
    if (item.contains("pans")) track.pans = readPoints(item["pans"], -2, 2);
    if (item.contains("plugin")) track.plugin = readPlugin(item["plugin"]);
    if (item.contains("effects")) track.effects = readEffects(item["effects"]);
    static constexpr std::array<std::tuple<const char*, float, float>, 5> kChanging = {
        {{"bass", -kMostTone, kMostTone},
         {"middle", -kMostTone, kMostTone},
         {"treble", -kMostTone, kMostTone},
         {"even", 0, 1},
         {"echo", 0, 10}}};
    if (item.contains("changes"))
        for (size_t i = 0; i < kChanging.size(); ++i)
            if (const auto& [name, low, high] = kChanging[i]; item["changes"].contains(name))
                track.changes[i] = readPoints(item["changes"][name], low, high);
    track.loud = number(item, "loud", 1, 0, 100);
    const int bus = item.value("bus", 0); // counted from 1
    need(bus >= 0, "bus");
    if (bus > 0) track.bus = size_t(bus - 1);
    if (item.contains("pedals")) {
        need(item["pedals"].size() <= kMaxNotes, "too many pedals");
        Flicks last = 0;
        for (const auto& each : item["pedals"]) {
            const Pedal pedal{each.at("start"), each.at("length")};
            need(pedal.start >= last && pedal.start <= kLongest, "pedal");
            need(pedal.length > 0 && pedal.length <= kLongest, "pedal length");
            last = pedal.start + pedal.length;
            track.pedals.push_back(pedal);
        }
    }
    return track;
}

} // namespace

Plan read(const nlohmann::json& json) {
    try {
        if (const int version = json.at("version"); version != kVersion)
            throw std::runtime_error("this engine reads plan version " + std::to_string(kVersion) + ", not " +
                                     std::to_string(version));
        Plan plan;
        plan.length = json.at("length");
        need(plan.length >= 0 && plan.length <= kLongest, "length");
        plan.gain = number(json, "gain", 1, 0, 100);
        if (json.contains("room")) plan.room = readRoom(json["room"]);
        need(json.at("tracks").size() <= kMaxTracks, "too many tracks");
        for (const auto& item : json.at("tracks")) plan.tracks.push_back(readTrack(item, json));
        const auto buses = json.value("buses", nlohmann::json::array());
        need(plan.tracks.size() + buses.size() <= kMaxTracks, "too many buses");
        for (const auto& item : buses) plan.buses.push_back(readTrack(item, json));
        for (const auto& track : plan.tracks) need(!track.bus || *track.bus < plan.buses.size(), "bus");
        for (size_t i = 0; i < plan.buses.size(); ++i) {
            const auto& bus = plan.buses[i].bus;
            need(!bus || (*bus > i && *bus < plan.buses.size()), "bus");
        }
        if (json.contains("effects")) plan.effects = readEffects(json["effects"]);
        double echoes = 0;
        const auto count = [&](const std::vector<Effect>& effects) {
            for (const auto& effect : effects) {
                const auto& points = effect.changes[size_t(Value::seconds)];
                float longest = effect.values[size_t(Value::seconds)];
                for (const auto& point : points) longest = std::max(longest, point.value);
                echoes += longest;
            }
        };
        for (const auto& track : plan.tracks) count(track.effects);
        for (const auto& bus : plan.buses) count(bus.effects);
        count(plan.effects);
        need(echoes <= kMostEchoes, "delays use too much memory");
        need(json.at("notes").size() <= kMaxNotes, "too many notes");
        plan.notes.reserve(json.at("notes").size());
        for (const auto& item : json.at("notes")) {
            const Note note{item.at("start"), item.at("length"), item.at("track"), item.at("key"), item.at("velocity")};
            need(note.start >= 0 && note.start <= kLongest, "start");
            need(note.length > 0 && note.length <= kLongest, "note length");
            need(note.track >= 0 && size_t(note.track) < plan.tracks.size(), "track");
            need(note.key >= 0 && note.key <= 127, "key");
            need(note.velocity >= 1 && note.velocity <= 127, "velocity");
            plan.notes.push_back(note);
        }
        const auto clips = json.value("clips", nlohmann::json::array());
        need(clips.size() <= kMaxClips, "too many clips");
        for (const auto& item : clips) {
            const Clip clip{item.at("start"), item.at("length"), item.at("track")};
            need(clip.start >= 0 && clip.start <= kLongest, "start");
            need(clip.length > 0 && clip.length <= kLongest, "clip length");
            need(clip.track >= 0 && size_t(clip.track) < plan.tracks.size(), "track");
            need(!plan.tracks[size_t(clip.track)].clip.empty(), "a track without a sound file");
            plan.clips.push_back(clip);
        }
        std::stable_sort(plan.notes.begin(), plan.notes.end(),
                         [](const Note& a, const Note& b) { return a.start < b.start; });
        return plan;
    } catch (const nlohmann::json::exception& error) {
        throw std::runtime_error(std::string("wrong plan: ") + error.what());
    }
}

} // namespace musica::plan
