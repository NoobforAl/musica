// What the scheduler needs from anything that can play notes. A sampler or synth can be
// replaced without touching the rest.
#pragma once

#include <memory>
#include <string>

namespace musica::voices {

// The most samples asked for at once.
constexpr int kBlock = 256;

class Instrument {
public:
    Instrument() = default;
    Instrument(const Instrument&) = delete;
    Instrument& operator=(const Instrument&) = delete;
    virtual ~Instrument() = default;

    // offset is the place in the next block, in samples.
    virtual void noteOn(int offset, int key, int velocity) = 0;
    virtual void noteOff(int offset, int key) = 0;

    // The pedal of a piano goes down or up. This is only for its noise: the notes end when noteOff says so.
    virtual void pedal(int /*offset*/, bool /*down*/) {}

    // Replaces the content of both channels.
    virtual void render(float* left, float* right, int frames) = 0;

    // Stops every note at once.
    virtual void silence() = 0;

    // How many samples its sound comes too late.
    virtual int latency() const { return 0; }

    // What went wrong, in a sentence for people, or empty.
    virtual std::string trouble() const { return {}; }
};

// The built-in synth. tone is one of the names in docs/spec/plan.md; others sound "struck".
std::unique_ptr<Instrument> makeSynth(const std::string& tone, int rate);

// Recorded sounds from an SFZ file, or from its text if there is one. Throws std::runtime_error if it cannot be used.
std::unique_ptr<Instrument> makeSampler(const std::string& sfz, const std::string& text, int rate);

} // namespace musica::voices
