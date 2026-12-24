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

// The ending of the name chooses the format. A failed attempt leaves an existing file unchanged.
Saved save(schedule::Renderer& renderer, const std::filesystem::path& file,
           const std::map<std::string, std::string>& tags);

} // namespace muse::output
