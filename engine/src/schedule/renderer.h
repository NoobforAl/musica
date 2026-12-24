// Turns a plan into sound, block by block. Speakers and files use the same code, so they
// always sound the same.
#pragma once

#include <array>
#include <cstdint>
#include <memory>
#include <optional>
#include <string>
#include <vector>

#include "effects/limiter.h"
#include "effects/room.h"
#include "effects/tone.h"
#include "plan/plan.h"
#include "voices/instrument.h"

namespace muse::schedule {

constexpr int kBlock = voices::kBlock;

class Renderer {
public:
    // With apart, the sound of each player can be had alone too: see alone.
    Renderer(const plan::Plan& plan, int rate, bool apart = false);

    // Continues from another place. Notes that began before it are left out.
    void seek(plan::Flicks time);

    // Writes the next kBlock samples of left and right, in turns. Returns false, writing
    // nothing, once the music has ended and died away.
    bool block(float* out);

    std::int64_t position() const { return position_; } // in samples from the start of the piece
    int rate() const { return rate_; }

    // Plays everything louder or softer, as if the plan had said so. 1 changes nothing.
    void lift(double gain) { lift_ = float(gain); }

    // The most that the loudest moments were turned down; 1 is not at all.
    float least() const { return limiter_.least(); }

    // The names of the players that can be heard alone, and what one of them did in the last
    // block. All of them together are exactly what block wrote.
    size_t players() const { return apart_ ? groups_.size() : 0; }
    const std::string& name(size_t player) const { return groups_[player].name; }
    const std::vector<float>& alone(size_t player) const { return groups_[player].out; }

private:
    using Block = std::array<float, size_t(kBlock) * 2>;

    struct Event {
        std::int64_t at;
        int key;
        int velocity; // 0 ends the note
    };
    struct Point {
        std::int64_t at;
        float value;
    };
    using Curve = std::vector<Point>;
    struct Clip {
        std::int64_t from, until;
    };
    struct Track {
        std::unique_ptr<voices::Instrument> instrument; // none for a clip
        std::vector<float> sound;                       // of a clip, in stereo
        std::vector<Clip> clips;
        float gain;
        float pan;
        float echo;
        effects::Tone tone;
        effects::Even even;
        std::vector<Curve> fades;
        Curve pans;
        size_t group;
        std::optional<size_t> space; // in the group
        std::vector<Event> events;
        size_t next = 0;
    };
    struct Space {
        plan::Room size;
        effects::Room room;
        Block in{};
    };
    // Players whose sound is mixed together: everyone, or one player if they are wanted apart.
    struct Group {
        std::string name;
        std::vector<Space> spaces;
        std::vector<float> now, out;
    };

    static float value(const Curve& curve, std::int64_t at);
    static std::array<float, 2> sides(const Track& track, std::int64_t at);

    size_t groupOf(const std::string& name);
    std::optional<size_t> spaceOf(Group& group, const plan::Room& size) const;
    void addClips(Track& track);
    void play(Track& track);
    bool mix(Block& out);

    int rate_;
    bool apart_;
    float gain_;
    float lift_ = 1;
    std::int64_t end_;
    std::int64_t position_ = 0; // of what block writes next
    std::int64_t ahead_ = 0;    // of what mix makes next: one block later, for the limiter
    bool started_ = false;
    bool more_ = true;
    int quiet_ = 0; // samples of silence after the end
    std::vector<Track> tracks_;
    std::vector<Group> groups_;
    effects::Limiter limiter_;
    std::array<float, kBlock> left_{}, right_{};
};

} // namespace muse::schedule
