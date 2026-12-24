// The sound of a room: many quiet echoes that die away, lower tones last.
#pragma once

#include <array>
#include <vector>

namespace muse::effects {

class Room {
public:
    // seconds is how long a sound takes to die away (60 dB). amount is how loud the echoes of a
    // held sound are, next to the sound itself.
    Room(float seconds, float amount, int rate);

    // Adds the room to left and right, which take turns.
    void add(float* sound, int frames);

    void silence();

private:
    static constexpr size_t kLines = 8;

    struct Line {
        std::vector<float> echo;
        size_t at = 0;
        float keep = 0; // left after one round
        float dull = 0; // the last value, for taking away high tones
    };

    std::array<Line, kLines> lines_;
    std::vector<float> before_; // the short silence before the first echo
    size_t beforeAt_ = 0;
    float soften_;
    float deep_;                  // how fast lows_ follows the sound
    std::array<float, 2> lows_{}; // what is kept out of the room, because deep echoes blur the music
    float level_ = 0;
};

} // namespace muse::effects
