// The music to play, as sent by the musica command. The format is in docs/spec/plan.md.
#pragma once

#include <array>
#include <cstdint>
#include <nlohmann/json_fwd.hpp>
#include <optional>
#include <string>
#include <vector>

#include "voices/design.h"

namespace musica::plan {

constexpr int kVersion = 3;

// Times are counted in units of 1/705,600,000 second, which fit every usual sample rate exactly.
using Flicks = std::int64_t;
constexpr Flicks kPerSecond = 705'600'000;

// How loud a track is at a time, or how far to one side. Between two points it changes evenly.
struct Point {
    Flicks at = 0;
    float value = 1;
};

struct Room {
    float seconds = 0; // how long it takes to die away; 0 for no room
    float amount = 0;  // how loud its echoes are, next to the players
    bool operator==(const Room&) const = default;
};

// An effect, in the order in which they are used.
enum class Kind : std::uint8_t { lowpass, highpass, boost, compressor, distortion, chorus, delay, plugin };
enum class Value : std::uint8_t { hertz, sharp, decibels, ratio, attack, release, gain, amount, seconds, feedback };
constexpr size_t kValues = 10;

// A program from someone else, which the musica command has found and the person has allowed.
struct Plugin {
    struct Param {
        std::uint32_t id = 0;
        float value = 0; // in the units of the plugin
        std::vector<Point> changes;
    };
    std::string name; // for messages
    std::string file; // with its full name
    std::string id;
    std::vector<Param> params;
};

struct Effect {
    Kind kind = Kind::lowpass;
    std::array<float, kValues> values{};
    std::array<std::vector<Point>, kValues> changes; // by time, in place of the value
    std::optional<Plugin> plugin;
};

// A time when the strings of a piano are free, because its pedal is down.
struct Pedal {
    Flicks start = 0;
    Flicks length = 0;
};

struct Track {
    std::string name;
    std::string synth;   // tone of the built-in synth: struck, plucked, bowed, ...
    std::string sfzText; // content of sfz, if it must not be read from the disk
    std::string sfz;     // recorded instrument to use in place of the synth, or empty
    float sfzGain = 1;   // makes recordings from different places equally loud
    float gain = 1;      // 1 leaves the sound as it is
    float pan = 0;       // -1 is left, 1 is right
    float bass = 0;      // these three in decibels, more or less
    float middle = 0;
    float treble = 0;
    float even = 0;                        // 1 brings loud and soft closest together
    float echo = 1;                        // how much of it goes into the room
    std::optional<Room> room;              // in place of the room of the others
    std::vector<std::vector<Point>> fades; // each by time; they are multiplied
    std::vector<Point> pans;               // by time; added to pan
    std::string clip;                      // a sound file to play in place of an instrument
    std::optional<voices::Design> design;  // a synth in place of the built-in one
    std::optional<Plugin> plugin;          // an instrument, in place of both; they are played if it does not work
    std::vector<Effect> effects;           // before fades, gain and pan
    // Of bass, middle, treble, even and echo, in place of them. Each by time.
    std::array<std::vector<Point>, 5> changes;
    float loud = 1;            // what its sound is multiplied with later, as effects see it
    std::optional<size_t> bus; // where its sound goes, in place of the whole
    std::vector<Pedal> pedals; // in order
};

// A sound file, or its beginning, at one time.
struct Clip {
    Flicks start = 0;
    Flicks length = 0;
    int track = 0;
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
    float gain = 1; // of everything together
    Room room;
    std::vector<Track> tracks;
    std::vector<Track> buses;    // each is the sum of the tracks and buses before it that name it
    std::vector<Effect> effects; // on everything
    std::vector<Note> notes;     // by start
    std::vector<Clip> clips;
};

// Reads and checks a plan. Throws std::runtime_error if anything in it is wrong.
Plan read(const nlohmann::json& json);

// The nearest sample to a time.
inline std::int64_t frame(Flicks time, int rate) { return (time * rate + kPerSecond / 2) / kPerSecond; }

} // namespace musica::plan
