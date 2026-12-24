// Turns a plan into sound, block by block. Speakers and files use the same code, so they
// always sound the same.
#pragma once

#include <array>
#include <cstdint>
#include <memory>
#include <optional>
#include <vector>

#include "effects/room.h"
#include "plan/plan.h"
#include "voices/instrument.h"

namespace muse::schedule {

constexpr int kBlock = voices::kBlock;

class Renderer {
public:
    Renderer(const plan::Plan& plan, int rate);

    // Continues from another place. Notes that began before it are left out.
    void seek(plan::Flicks time);

    // Writes the next kBlock samples of left and right, in turns. Returns false, writing
    // nothing, once the music has ended and died away.
    bool block(float* out);

    std::int64_t position() const { return position_; } // in samples from the start of the piece
    int rate() const { return rate_; }

private:
    struct Event {
        std::int64_t at;
        int key;
        int velocity; // 0 ends the note
    };
    struct Point {
        std::int64_t at;
        float gain;
    };
    struct Track {
        std::unique_ptr<voices::Instrument> instrument;
        float left, right; // gain
        std::vector<Event> events;
        std::vector<Point> fade;
        size_t next = 0;
    };

    static float loudness(const std::vector<Point>& fade, std::int64_t at);

    int rate_;
    float gain_;
    std::int64_t end_;
    std::int64_t position_ = 0;
    int quiet_ = 0; // samples of silence after the end
    std::vector<Track> tracks_;
    std::optional<effects::Room> room_;
    std::array<float, kBlock> left_{}, right_{};
};

} // namespace muse::schedule
