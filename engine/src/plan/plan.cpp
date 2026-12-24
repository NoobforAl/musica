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
constexpr size_t kMaxPoints = 200'000;
constexpr size_t kMaxFades = 8;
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
        for (const auto& item : json.at("tracks")) {
            Track track;
            track.name = item.value("name", "");
            track.synth = item.value("synth", "");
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

} // namespace muse::plan
