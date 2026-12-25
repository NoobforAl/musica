// Saves a piece as a sound file, and measures how loud it is.
#pragma once

#include <cstdint>
#include <filesystem>
#include <map>
#include <optional>
#include <string>
#include <vector>

#include "schedule/renderer.h"

namespace musica::output {

struct Saved {
    struct Player {
        std::string name;
        double loudness = 0; // LUFS
    };

    double seconds = 0;
    float peak = 0;           // the highest wave; 1 is the most that fits
    double held = 0;          // decibels that the loudest moment was turned down to fit
    double loudness = 0;      // LUFS
    std::int64_t loudest = 0; // where the loudest 3 seconds begin, in samples from the start of the piece
    std::vector<Player> players;
};

struct Wish {
    plan::Flicks from = 0;
    std::map<std::string, std::string> tags;
    std::optional<double> loudness;                       // LUFS
    std::map<std::string, std::filesystem::path> players; // WAV files for players alone, by name
};

// The ending of the name chooses the format. An existing file is replaced; the musica command
// gives the name of a new temporary file, and renames it when everything has worked. Without a
// name, nothing is written and the music is only measured.
Saved save(schedule::Renderer& renderer, const std::filesystem::path& file, const Wish& wish);

} // namespace musica::output
