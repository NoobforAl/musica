// The tone knobs of an amplifier, and a hand on the volume that keeps a player even.
#pragma once

#include <array>
#include <cstddef>

namespace musica::effects {

// One filter for left and right.
class Filter {
public:
    struct Shape {
        double b0 = 1, b1 = 0, b2 = 0, a1 = 0, a2 = 0;
    };
    Filter() = default;
    explicit Filter(const Shape& shape) : shape_(shape) {}

    double run(size_t side, double in) {
        auto& [one, two] = state_[side];
        const double out = (shape_.b0 * in) + one;
        one = (shape_.b1 * in) - (shape_.a1 * out) + two;
        two = (shape_.b2 * in) - (shape_.a2 * out);
        return out;
    }
    void silence() { state_ = {}; }
    void set(const Shape& shape) { shape_ = shape; }

private:
    Shape shape_;
    std::array<std::array<double, 2>, 2> state_{};
};

// Bass, middle and treble, in decibels more or less. With 0 the sound is not touched.
class Tone {
public:
    Tone(float bass, float middle, float treble, int rate);
    void set(float bass, float middle, float treble, int rate); // while it plays
    void run(float* left, float* right, int frames);
    void silence();

private:
    std::array<Filter, 3> filters_;
    std::array<bool, 3> used_;
};

// Brings loud and soft notes closer to each other. amount is from 0, nothing, to 1.
class Even {
public:
    // gain is what the player is multiplied with later, before any volume.
    Even(float amount, float gain, int rate);
    void set(float amount) { amount_ = amount; }
    void run(float* left, float* right, int frames);
    void silence();

private:
    float amount_;
    double before_;           // of the wave, squared
    double hear_, down_, up_; // how fast the ear and the hand follow
    double power_ = 0;
    double gain_ = 0; // decibels
};

} // namespace musica::effects
