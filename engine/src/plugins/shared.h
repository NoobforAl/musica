// The memory that Musica and a plugin in its own program (musica-plugin-host) both see. They take
// turns: Musica writes and signals, the host answers and signals. Nothing that comes from the
// host can be trusted, because the plugin could write here too.
#pragma once

#include <array>
#include <cstdint>

namespace musica::plugins {

constexpr std::uint32_t kLayout = 1; // changes when this file does
constexpr int kFrames = 256;
constexpr size_t kMostEvents = 1024;

// Two programs read these, so their size is part of the layout.
// NOLINTBEGIN(performance-enum-size)
enum class Command : std::uint32_t { process, reset, quit };
enum class State : std::uint32_t { loading, ready, failed };
enum class What : std::uint32_t { noteOff, noteOn, param };
// NOLINTEND(performance-enum-size)

struct Event {
    std::int32_t at; // in samples from the start of the block
    What what;
    std::int32_t key;
    std::uint32_t param;
    double value; // of a param in its own units, or how hard a key is struck, from 0 to 1
};

struct Shared {
    // Written once by Musica, before the host starts.
    std::uint32_t layout;
    std::uint32_t instrument; // 1 if it plays notes, 0 if it changes a sound
    double rate;
    std::array<char, 4096> file; // UTF-8, ends with 0, like id and text
    std::array<char, 256> id;

    // Written by the host.
    State state;
    std::uint32_t latency;      // samples
    std::array<char, 256> text; // why it failed

    // Written by Musica for each block.
    Command command;
    std::int32_t frames;
    std::int64_t at;
    std::uint32_t count;
    std::array<Event, kMostEvents> events;

    // In place of each other: the sound before and after.
    std::array<std::array<float, kFrames>, 2> sound;
};

} // namespace musica::plugins
