// The sound of a room: many quiet echoes that die away, high tones first.
#pragma once

#include <array>
#include <cstdint>
#include <vector>

namespace musica::effects {

class Room {
public:
    // seconds is how long a sound takes to die away (60 dB). amount is how loud the echoes of a
    // held sound are, next to the sound itself.
    Room(float seconds, float amount, int rate);

    // Adds the echoes of one sound to another. In both, left and right take turns.
    void add(const float* sound, float* out, int frames);

    void silence();

private:
    static constexpr size_t kLines = 16;
    static constexpr size_t kBlurs = 4;

    // Spreads one sound over a short time without changing its tone.
    struct Blur {
        std::vector<float> echo;
        size_t at = 0;
        float amount = 0;
    };
    struct Line {
        std::vector<float> echo;
        size_t at = 0;
        double turn = 0; // where it is in its slow movement
        double pace = 0; // of that movement, for each sample
        float early = 0; // by how many samples it is heard sooner now
        float keep = 0;  // left after one round
        float dull = 0;  // how much of the last value stays, which takes away high tones
        float last = 0;
    };

    void add(const float* sound, float* out, int frames, std::array<float, kLines>& steps);

    std::array<Line, kLines> lines_;
    std::array<std::array<Blur, kBlurs>, 2> blurs_;
    std::vector<float> before_; // the short silence before the first echo
    size_t beforeAt_ = 0;
    float move_;                  // samples
    float deep_;                  // how fast lows_ follows the sound
    std::array<float, 2> lows_{}; // what is kept out of the room, because deep echoes blur the music
    float level_ = 0;
};

} // namespace musica::effects
