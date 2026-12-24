#include "plan/plan.h"

#include <algorithm>
#include <cmath>
#include <nlohmann/json.hpp>
#include <stdexcept>

namespace muse::plan {

namespace {

constexpr Flicks kLongest = kPerSecond * 60 * 60 * 12;
constexpr size_t kMaxTracks = 256;
constexpr size_t kMaxNotes = 1'000'000;
constexpr size_t kMaxPoints = 1000;

void need(bool ok, const char* what) {
    if (!ok) throw std::runtime_error(std::string("wrong plan: ") + what);
}

float number(const nlohmann::json& json, const char* name, float usual, float low, float high) {
    const auto value = json.value(name, usual);
    need(std::isfinite(value) && value >= low && value <= high, name);
    return value;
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
        if (json.contains("room")) {
            plan.roomSeconds = number(json["room"], "seconds", 0, 0, 10);
            plan.roomAmount = number(json["room"], "amount", 0, 0, 1);
        }
        need(json.at("tracks").size() <= kMaxTracks, "too many tracks");
        for (const auto& item : json.at("tracks")) {
            Track track;
            track.name = item.value("name", "");
            track.synth = item.value("synth", "");
            track.sfz = item.value("sfz", "");
            if (json.contains("texts")) track.sfzText = json["texts"].value(track.sfz, "");
            track.sfzGain = number(item, "sfzGain", 1, 0, 100);
            track.gain = number(item, "gain", 1, 0, 10);
            track.pan = number(item, "pan", 0, -1, 1);
            if (item.contains("fade")) {
                need(item["fade"].size() <= kMaxPoints, "too many points");
                for (const auto& each : item["fade"]) {
                    const Point point{each.at("at"), number(each, "gain", 1, 0, 1)};
                    need(point.at >= (track.fade.empty() ? 0 : track.fade.back().at) && point.at <= kLongest, "fade");
                    track.fade.push_back(point);
                }
            }
            plan.tracks.push_back(std::move(track));
        }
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
        std::stable_sort(plan.notes.begin(), plan.notes.end(),
                         [](const Note& a, const Note& b) { return a.start < b.start; });
        return plan;
    } catch (const nlohmann::json::exception& error) {
        throw std::runtime_error(std::string("wrong plan: ") + error.what());
    }
}

} // namespace muse::plan
