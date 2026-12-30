// Measures how loud music sounds to people (ITU-R BS.1770 and EBU R 128), and how high its
// waves really are.
#pragma once

#include <array>
#include <cstdint>
#include <vector>

#include "effects/tone.h"

namespace musica::effects {

// The highest place of a wave often lies between two samples. This finds it, 6 samples late.
class Crest {
public:
    static constexpr int kLate = 6;

    // The highest place between the samples that came 6 and 5 before this one.
    float next(float sample);
    void silence();

private:
    static constexpr size_t kLength = 12;
    std::array<float, kLength * 2> last_{}; // written twice, so that it can be read in one piece
    size_t at_ = 0;
};

class Loudness {
public:
    // Finding the highest wave takes most of the time, so it can be left out.
    explicit Loudness(int rate, bool peaks = true);

    // Left and right take turns.
    void hear(const float* sound, int frames);

    // In LUFS, over everything that was heard. Silence is far below -70.
    double whole() const;

    // Where the loudest 3 seconds begin, in samples.
    std::int64_t loudest() const { return loudestAt_; }

    // The highest wave, unless it was left out; 1 is the most that a file can hold.
    float peak() const { return peak_; }

private:
    static constexpr size_t kSteps = 4;  // of 100 ms, in one block of 400 ms
    static constexpr size_t kPlace = 30; // of 100 ms, in 3 seconds

    std::array<Filter, 2> ear_;
    std::array<Crest, 2> crest_;
    std::int64_t step_; // samples in 100 ms
    bool peaks_;
    std::int64_t heard_ = 0;
    double sum_ = 0;
    std::vector<double> powers_; // of each 100 ms
    double most_ = 0;
    std::int64_t loudestAt_ = 0;
    float peak_ = 0;
};

} // namespace musica::effects
