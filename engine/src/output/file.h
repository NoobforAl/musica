// Saves a piece as a sound file.
#pragma once

#include <filesystem>
#include <map>
#include <string>

#include "schedule/renderer.h"

namespace muse::output {

struct Saved {
    double seconds = 0;
    float peak = 0; // above 1, the loudest moments were cut off
};

// The ending of the name chooses the format. An existing file is replaced; the muse command
// gives the name of a new temporary file, and renames it when everything has worked.
Saved save(schedule::Renderer& renderer, const std::filesystem::path& file,
           const std::map<std::string, std::string>& tags);

} // namespace muse::output
