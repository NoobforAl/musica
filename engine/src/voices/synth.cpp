// The built-in synth: simple tones made of sine waves, so that a piece can be heard without
// downloading anything. It is not meant to sound like the real instruments.
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdint>
#include <map>
#include <numbers>
#include <vector>

#include "voices/instrument.h"

namespace musica::voices {

namespace {

constexpr int kPartials = 8;
constexpr size_t kMaxVoices = 256;
constexpr float kLevel = 0.12F;    // one loud note; leaves room for many together
constexpr float kSilent = 0.0001F; // a voice this quiet has ended

struct Tone {
    std::array<double, kPartials> partials; // strength of 1, 2, 3 ... times the pitch
    double attack;                          // seconds until full loudness
    double fade;                            // seconds until a held middle C is 60 dB softer; 0 holds for ever
    double release;                         // the same, after the note ends
};

const std::map<std::string, Tone> kTones = {
    {"struck", {{1, 0.5, 0.25, 0.15, 0.08, 0.05, 0.03, 0.02}, 0.002, 6, 0.3}},
    {"plucked", {{1, 0.6, 0.45, 0.25, 0.2, 0.1, 0.08, 0.05}, 0.001, 3, 0.25}},
    {"bowed", {{1, 0.6, 0.45, 0.35, 0.25, 0.18, 0.12, 0.1}, 0.06, 0, 0.25}},
    {"blown", {{1, 0.25, 0.1, 0.04, 0.02, 0, 0, 0}, 0.04, 0, 0.15}},
    {"reed", {{1, 0.15, 0.6, 0.12, 0.35, 0.08, 0.15, 0.05}, 0.03, 0, 0.15}},
    {"brass", {{1, 0.8, 0.65, 0.5, 0.35, 0.25, 0.15, 0.1}, 0.04, 0, 0.2}},
    {"organ", {{1, 0.7, 0.3, 0.5, 0, 0.2, 0, 0.25}, 0.01, 0, 0.15}},
    {"voice", {{1, 0.5, 0.3, 0.1, 0.05, 0.03, 0, 0}, 0.08, 0, 0.25}},
};

struct Drum {
    double low, high; // pitch at the end and at the start; 0 for none
    double noise;     // share of noise
    double fade;      // seconds until 60 dB softer
};

// By General MIDI key.
const std::map<int, Drum> kDrums = {
    {36, {50, 130, 0.02, 0.35}}, {38, {180, 220, 0.7, 0.25}},  {37, {800, 900, 0.3, 0.06}}, {41, {80, 110, 0.05, 0.6}},
    {45, {110, 150, 0.05, 0.5}}, {48, {150, 200, 0.05, 0.45}}, {42, {0, 0, 1, 0.08}},       {46, {0, 0, 1, 0.5}},
    {49, {0, 0, 1, 1.8}},        {51, {520, 520, 0.8, 1.0}},
};

// The factor per sample that makes a sound 60 dB softer in the given time.
double factor(double seconds, int rate) { return seconds > 0 ? std::pow(0.001, 1 / (seconds * rate)) : 1; }

float loudness(int velocity) { return kLevel * float(std::pow(velocity / 127.0, 1.5)); }

// Common to both kinds of voice: when it starts and ends, and its loudness over time.
struct Envelope {
    int key = 0;
    int wait = 0;  // samples until it starts
    int hold = -1; // samples until it ends, or -1 when the end is not known yet
    float level = 0;
    float attack = 1; // grows to 1
    float attackStep = 0;
    float release = 1;
    float releaseStep = 1;
};

struct Voice : Envelope {
    // Each partial is a point going round a circle, which needs no sine for each sample.
    std::array<double, kPartials> x{}, y{}, turnX{}, turnY{};
    int partials = 0;
};

class Synth final : public Instrument {
public:
    Synth(const Tone& tone, int rate) : tone_(tone), rate_(rate) {
        voices_.reserve(kMaxVoices);
        double sum = 0;
        for (const double p : tone.partials) sum += p * p;
        scale_ = 1 / std::sqrt(sum);
    }

    void noteOn(int offset, int key, int velocity) override {
        if (voices_.size() == kMaxVoices) voices_.erase(voices_.begin()); // the oldest
        Voice voice;
        voice.key = key;
        voice.wait = offset;
        voice.level = loudness(velocity);
        voice.attack = 0;
        voice.attackStep = float(1 / (tone_.attack * rate_));
        voice.releaseStep = float(factor(tone_.release, rate_));
        const double hertz = 440 * std::pow(2, (key - 69) / 12.0);
        // High strings and bars fade sooner than low ones.
        const double fade = tone_.fade * std::pow(2, (60 - key) / 24.0);
        for (int i = 0; i < kPartials; ++i) {
            const double pitch = hertz * (i + 1);
            if (pitch > rate_ * 0.45) break; // too high for the sample rate
            const double angle = 2 * std::numbers::pi * pitch / rate_;
            const double shrink = factor(fade / (1 + (i * 0.5)), rate_);
            voice.x[i] = tone_.partials[i] * scale_;
            voice.turnX[i] = std::cos(angle) * shrink;
            voice.turnY[i] = std::sin(angle) * shrink;
            voice.partials = i + 1;
        }
        voices_.push_back(voice);
    }

    void noteOff(int offset, int key) override {
        for (auto& voice : voices_)
            if (voice.key == key && voice.hold < 0) {
                voice.hold = std::max(offset, voice.wait + 1);
                return;
            }
    }

    void render(float* left, float* right, int frames) override {
        std::fill_n(left, frames, 0.0F);
        for (auto& voice : voices_) play(voice, left, frames);
        std::copy_n(left, frames, right);
        std::erase_if(voices_, [](const Voice& voice) { return ended(voice); });
    }

    void silence() override { voices_.clear(); }

private:
    static bool ended(const Voice& voice) {
        if (voice.wait > 0) return false;
        double size = 0;
        for (int i = 0; i < voice.partials; ++i) size += std::abs(voice.x[i]) + std::abs(voice.y[i]);
        return size * voice.release < kSilent;
    }

    static void play(Voice& voice, float* out, int frames) {
        const int start = std::min(voice.wait, frames);
        for (int i = start; i < frames; ++i) {
            double sum = 0;
            for (int p = 0; p < voice.partials; ++p) {
                sum += voice.y[p];
                const double x = (voice.x[p] * voice.turnX[p]) - (voice.y[p] * voice.turnY[p]);
                voice.y[p] = (voice.x[p] * voice.turnY[p]) + (voice.y[p] * voice.turnX[p]);
                voice.x[p] = x;
            }
            if (voice.hold >= 0 && i >= voice.hold) voice.release *= voice.releaseStep;
            voice.attack = std::min(1.0F, voice.attack + voice.attackStep);
            out[i] += float(sum) * voice.level * voice.attack * voice.release;
        }
        voice.wait -= start;
        if (voice.hold >= 0) voice.hold = std::max(0, voice.hold - frames);
    }

    Tone tone_;
    int rate_;
    double scale_ = 1;
    std::vector<Voice> voices_;
};

struct Hit : Envelope {
    double phase = 0, hertz = 0, low = 0, noise = 0, fall = 1;
    float last = 0;
    std::uint32_t random = 1; // each hit has the same noise, so the same music sounds the same
};

class Drums final : public Instrument {
public:
    explicit Drums(int rate) : rate_(rate) { hits_.reserve(kMaxVoices); }

    void noteOn(int offset, int key, int velocity) override {
        if (hits_.size() == kMaxVoices) hits_.erase(hits_.begin());
        const auto found = kDrums.find(key);
        const Drum& drum = found == kDrums.end() ? kDrums.at(37) : found->second;
        Hit hit;
        hit.key = key;
        hit.wait = offset;
        hit.level = loudness(velocity) * 1.5F;
        hit.releaseStep = float(factor(drum.fade, rate_));
        hit.hertz = drum.high;
        hit.low = drum.low;
        hit.noise = drum.noise;
        hit.fall = std::pow(0.01, 1 / (0.1 * rate_));
        hit.random = 0x9E3779B9U + std::uint32_t(key);
        hits_.push_back(hit);
    }

    void noteOff(int, int) override {} // drums ring on

    void render(float* left, float* right, int frames) override {
        std::fill_n(left, frames, 0.0F);
        for (auto& hit : hits_) play(hit, left, frames);
        std::copy_n(left, frames, right);
        std::erase_if(hits_, [](const Hit& hit) { return hit.release < kSilent; });
    }

    void silence() override { hits_.clear(); }

private:
    void play(Hit& hit, float* out, int frames) const {
        const int start = std::min(hit.wait, frames);
        for (int i = start; i < frames; ++i) {
            hit.random ^= hit.random << 13U;
            hit.random ^= hit.random >> 17U;
            hit.random ^= hit.random << 5U;
            const float white = (float(hit.random) / 2147483648.0F) - 1;
            const float bright = white - hit.last; // mostly high sounds
            hit.last = white;
            const double tone = hit.low > 0 ? std::cos(hit.phase) : 0;
            hit.phase += 2 * std::numbers::pi * hit.hertz / rate_;
            hit.hertz = hit.low + ((hit.hertz - hit.low) * hit.fall);
            out[i] += float((tone * (1 - hit.noise)) + (bright * 0.5 * hit.noise)) * hit.level * hit.release;
            hit.release *= hit.releaseStep;
        }
        hit.wait -= start;
    }

    int rate_;
    std::vector<Hit> hits_;
};

} // namespace

std::unique_ptr<Instrument> makeSynth(const std::string& tone, int rate) {
    if (tone == "drums") return std::make_unique<Drums>(rate);
    const auto found = kTones.find(tone);
    return std::make_unique<Synth>(found == kTones.end() ? kTones.at("struck") : found->second, rate);
}

} // namespace musica::voices
