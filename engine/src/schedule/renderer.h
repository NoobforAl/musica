// Turns a plan into sound, block by block. Speakers and files use the same code, so they
// always sound the same.
#pragma once

#include <array>
#include <cstdint>
#include <memory>
#include <optional>
#include <string>
#include <vector>

#include "effects/between.h"
#include "effects/chain.h"
#include "effects/room.h"
#include "effects/strings.h"
#include "effects/tone.h"
#include "plan/plan.h"
#include "schedule/master.h"
#include "voices/instrument.h"

namespace musica::schedule {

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

    // The most that the loudest moments were turned down; 1 is not at all.
    float least() const { return master_.least(); }

    // For files. The next block before the last step, with each player alone if they are wanted.
    // It goes on without an end: over tells when to stop.
    void make(Block& all, std::vector<Block>& alone);

    // Whether the piece has ended at a place, after so many silent samples.
    bool over(std::int64_t at, std::int64_t quiet) const;

    // Whether nobody would hear a block, also if it is made louder.
    static bool silent(const Block& block, float louder);

    // What went wrong with plugins since the last time, in sentences for people.
    std::vector<std::string> troubles();

    // The names of the players that can be heard alone, and what one of them did in the last
    // block. All of them together are exactly what block wrote.
    size_t players() const { return apart_ ? groups_.size() : 0; }
    const std::string& name(size_t player) const { return groups_[player].name; }
    const Block& alone(size_t player) const { return master_.alone()[player]; }

private:
    struct Event {
        std::int64_t at;
        int key;
        int velocity;       // 0 ends the note
        bool pedal = false; // and not a note: 1 is down, and 0 is up
    };
    using Curve = effects::Curve;
    struct Clip {
        std::int64_t from, until;
    };
    // What came into a bus: the sound itself, and what goes into each room of the group.
    struct Sum {
        struct Part {
            std::optional<size_t> space;
            std::array<float, kBlock> left{}, right{};
        };
        std::vector<Part> parts;
        Part& of(std::optional<size_t> space);
    };
    struct Track {
        std::unique_ptr<voices::Instrument> instrument;  // none for a clip
        std::shared_ptr<const std::vector<float>> sound; // of a clip, in stereo
        std::vector<Clip> clips;
        float gain;
        float pan;
        float echo;
        std::unique_ptr<effects::Strings> strings; // of a piano with a pedal
        effects::Tone tone;
        effects::Even even;
        std::vector<Curve> fades;
        Curve pans;
        size_t group;
        std::optional<size_t> space; // in the group
        std::vector<Event> events;
        size_t next = 0;
        std::optional<size_t> bus = {}; // in tracks_, where its sound goes in place of the group
        std::unique_ptr<Sum> sum = {};  // of a bus
        effects::Chain effects = {};
        std::array<Curve, 5> changes = {}; // of bass, middle, treble, even and echo
        bool changing = false;             // the first four of them
        std::array<float, 4> still = {};   // the same without changes
        // Plugins need time. What goes into them starts so many samples earlier that all players
        // are together again in the end. These say how much: at the start, before the effects,
        // and after them.
        std::int64_t start = 0, in = 0, out = 0;
        float echoAt(std::int64_t at) const { return changes[4].empty() ? echo : effects::value(changes[4], at); }
        bool echoes() const { return space && (echo > 0 || !changes[4].empty()); }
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
        Block now{};
    };

    static std::array<float, 2> sides(const Track& track, std::int64_t at);

    size_t groupOf(const std::string& name);
    std::optional<size_t> spaceOf(Group& group, const plan::Room& size) const;
    void addClips(Track& track);
    void addEffects(const plan::Plan& plan);
    void addLead(const plan::Plan& plan);
    void pass(Track& track);
    void shape(Track& track);
    void finish(Block& out);
    void play(Track& track);
    void mix(Block& out);

    int rate_;
    bool apart_;
    float gain_;
    std::int64_t end_;
    std::int64_t position_ = 0;             // of what block writes next
    std::int64_t lead_ = 0;                 // samples that are played before the start, only for plugins
    std::int64_t mainLate_ = 0;             // of the effects on everything
    std::vector<std::string> early_, told_; // troubles: from the start, and all that were given away
    std::int64_t ahead_ = 0;                // of what mix makes next: one block later, for the limiter
    std::int64_t quiet_ = 0;                // samples of silence until now
    std::vector<Track> tracks_;
    std::vector<Group> groups_;
    effects::Chain effects_; // on everything
    double pause_ = 0.1;     // seconds of silence after which the end is really the end
    double tail_ = 0;        // seconds that the last notes may ring
    Master master_;
    std::array<float, kBlock> left_{}, right_{};
};

} // namespace musica::schedule
