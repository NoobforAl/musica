// A synth that someone described in their piece.
#pragma once

#include <cstdint>
#include <memory>
#include <optional>
#include <vector>

namespace musica::voices {

class Instrument;

enum class Shape : std::uint8_t { sine, triangle, saw, square, noise };

struct Design {
    struct Wave {
        Shape shape = Shape::sine;
        double level = 1; // next to the other waves
        int octave = 0;
        double detune = 0; // cents; more than 0 makes two of it, one lower and one higher
    };
    struct Filter {
        double hertz = 0;
        double sharp = 0; // 0 to 1
    };
    std::vector<Wave> waves;
    double attack = 0.01, decay = 0, release = 0.2; // seconds
    double sustain = 1;
    std::optional<Filter> lowpass, highpass;
    double vibratoHertz = 0, vibratoCents = 0;
};

std::unique_ptr<Instrument> makeDesigned(const Design& design, int rate);

} // namespace musica::voices
