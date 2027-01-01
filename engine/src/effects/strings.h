// The strings of a piano that nobody plays. While the pedal is down they are free, and what the
// others play makes them hum.
#pragma once

#include <array>
#include <cstdint>
#include <vector>

namespace musica::effects {

class Strings {
public:
    explicit Strings(int rate);

    // The pedal goes down or up in the next block. offset is the place in it, in samples.
    void pedal(int offset, bool down);

    // Adds the hum to what is played.
    void run(float* left, float* right, int frames);

    // Stops the hum at once. down is where the pedal is now.
    void silence(bool down);

private:
    static constexpr size_t kTogether = 8; // so many are worked out at the same time
    using Lane = std::array<float, kTogether>;
    // Overtones of strings. Each one rings like a small bell, as a number that turns and shrinks.
    struct Bells {
        Lane x{}, y{};
        Lane turnX{}, turnY{};
        Lane push{};                               // how much of the music reaches them
        Lane leftX{}, leftY{}, rightX{}, rightY{}; // how they are heard on each side
    };
    struct Move {
        int offset;
        bool down;
    };

    void hum(float* left, float* right, int frames);

    std::vector<Bells> bells_;
    std::vector<Move> moves_; // in the next block
    bool down_ = false;
    bool still_ = true;   // nothing hums
    float open_ = 0;      // from 0 to 1, how far the strings are free
    float opening_;       // for each sample
    float damped_;        // what a damper leaves after one sample
    std::int64_t up_ = 0; // samples since the pedal went up
    std::int64_t quiet_;  // after so many, nothing is left
    std::vector<float> in_;
    std::vector<Lane> sumLeft_, sumRight_;
};

} // namespace musica::effects
