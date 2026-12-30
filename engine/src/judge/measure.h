// Plain measurements of a finished sound, to set two versions of the same music side by side.
#pragma once

#include <optional>

#include "media/audio_file.h"

namespace musica::judge {

constexpr int kRate = 48000;

struct Measured {
    std::optional<double> loudness; // LUFS; nothing for silence
    double peak = 0;                // the highest wave; 1 is the most that a file can hold
    int clicks = 0;                 // waves that jump, and what is around them does not
    std::optional<double> noise;    // decibels, next to the music; nothing if the sound is too short
    double brightness = 0;          // Hz: the middle of all frequencies
    double width = 0;               // the share of the sound that differs between the sides, from 0 to 1
};

// The sound has kRate samples per second. It is made equally loud first, so that a louder version
// does not look better. Loudness and peak are those from before.
Measured measure(media::Audio& sound);

} // namespace musica::judge
