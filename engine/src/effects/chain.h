// The effects that someone chose for a player, a piece or everything, one after another.
#pragma once

#include <array>
#include <cstdint>
#include <memory>
#include <string>
#include <vector>

#include "plan/plan.h"

namespace muse::effects {

// Left and right of one sound.
struct Lane {
    float* left;
    float* right;
};

class Chain {
public:
    class Effect;
    class Outside;

    // Several lanes are one sound in parts, such as the players themselves and what goes into
    // a room. They all get the same treatment, and the first lane decides how much.
    // loud is what the sound is multiplied with later, before any volume.
    Chain(const std::vector<plan::Effect>& effects, float loud, int rate, size_t lanes = 1);
    Chain();
    Chain(Chain&&) noexcept;
    Chain& operator=(Chain&&) noexcept;
    ~Chain();

    // Seconds of sound that each lane has to remember.
    static double memory(const std::vector<plan::Effect>& effects);

    // at is the place of the first sample in the piece.
    void run(const std::vector<Lane>& lanes, int frames, std::int64_t at);
    void silence();
    int latency();                             // samples that the sound comes too late; waits until its plugins are loaded
    void troubles(std::vector<std::string>& to) const; // what went wrong, in sentences for people
    void loud(float loud) { loud_ = loud; }

    bool empty() const { return steps_.empty(); }
    double pause() const { return pause_; } // seconds of silence that may come before more sound
    double ring() const { return ring_; }   // seconds until everything has died away

private:
    struct Point {
        std::int64_t at;
        float value;
    };
    struct Step {
        std::unique_ptr<Effect> effect;   // or
        std::unique_ptr<Outside> outside; // a plugin
        std::array<float, plan::kValues> values;
        std::array<std::vector<Point>, plan::kValues> changes;
        bool moves = false;
    };

    static float value(const std::vector<Point>& points, std::int64_t at, bool octaves);

    std::vector<Step> steps_;
    std::vector<Lane> part_;
    float loud_ = 1;
    size_t lanes_ = 0;
    double pause_ = 0, ring_ = 0;
};

} // namespace muse::effects
