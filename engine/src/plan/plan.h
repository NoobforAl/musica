// The music to play, as sent by the muse command. The format is in docs/spec/plan.md.
#pragma once

#include <cstdint>
#include <nlohmann/json_fwd.hpp>
#include <string>
#include <vector>

namespace muse::plan {

constexpr int kVersion = 1;

// Times are counted in units of 1/705,600,000 second, which fit every usual sample rate exactly.
using Flicks = std::int64_t;
constexpr Flicks kPerSecond = 705'600'000;

// How loud a track is at a time. Between two points it changes evenly.
struct Point {
    Flicks at = 0;
    float gain = 1;
};

struct Track {
    std::string name;
    std::string synth;       // tone of the built-in synth: struck, plucked, bowed, ...
    std::string sfzText;     // content of sfz, if it must not be read from the disk
    std::string sfz;         // recorded instrument to use in place of the synth, or empty
    float sfzGain = 1;       // makes recordings from different places equally loud
    float gain = 1;          // 1 leaves the sound as it is
    float pan = 0;           // -1 is left, 1 is right
    std::vector<Point> fade; // by time; empty if the loudness stays the same
};

struct Note {
    Flicks start = 0;
    Flicks length = 0;
    int track = 0;
    int key = 0;      // MIDI key, 60 is middle C
    int velocity = 0; // 1 to 127
};

struct Plan {
    Flicks length = 0;
    float gain = 1;        // of everything together
    float roomSeconds = 0; // how long the room takes to die away; 0 for no room
    float roomAmount = 0;  // how loud its echoes are, next to the players
    std::vector<Track> tracks;
    std::vector<Note> notes; // by start
};

// Reads and checks a plan. Throws std::runtime_error if anything in it is wrong.
Plan read(const nlohmann::json& json);

// The nearest sample to a time.
inline std::int64_t frame(Flicks time, int rate) { return (time * rate + kPerSecond / 2) / kPerSecond; }

} // namespace muse::plan
