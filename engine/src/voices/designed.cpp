// Plays a synth that someone described: waves, filters, loudness over time and vibrato.
#include <algorithm>
#include <array>
#include <cmath>
#include <map>
#include <mutex>
#include <numbers>

#include "effects/sweep.h"
#include "voices/design.h"
#include "voices/instrument.h"

namespace musica::voices {

namespace {

constexpr size_t kMaxVoices = 128;
constexpr float kLevel = 0.12F;     // one loud note, as in the built-in synth
constexpr double kSilent = 0.0001;  // a voice this quiet has ended
constexpr double kSoonest = 0.002;  // seconds; a sound that begins sooner clicks
constexpr double kShortest = 0.01;  // seconds; the same for its end, 60 dB softer
constexpr size_t kTable = 4096;     // samples of one wave
constexpr int kMostPartials = 1024; // more would not fit into a table
constexpr double kTau = 2 * std::numbers::pi;

using Table = std::array<float, kTable + 3>; // with one sample before and two after

// One wave in several versions. A sound cannot have parts above half the sample rate: they
// come back as false low tones. So high notes need waves with fewer partials.
class Waves {
public:
    explicit Waves(Shape shape) {
        std::vector<double> sum(kTable);
        std::vector<int> sizes;
        for (double n = 1; n < kMostPartials; n = std::max(n + 1, std::floor(n * 1.12))) sizes.push_back(int(n));
        sizes.push_back(kMostPartials);
        int done = 0;
        for (const int size : sizes) {
            while (done < size) add(shape, ++done, sum);
            auto& table = tables_[size];
            for (size_t i = 0; i < table.size(); ++i) table[i] = float(sum[(i + kTable - 1) % kTable]);
        }
    }

    // The version whose highest partial is not above a number.
    const Table& with(int partials) const { return std::prev(tables_.upper_bound(std::max(1, partials)))->second; }

    // Instruments with the same wave share it.
    static std::shared_ptr<const Waves> of(Shape shape) {
        static std::mutex lock;
        static std::map<Shape, std::weak_ptr<const Waves>> all;
        const std::scoped_lock hold(lock);
        auto found = all[shape].lock();
        if (!found) all[shape] = found = std::make_shared<const Waves>(shape);
        return found;
    }

private:
    // Each wave has the same power, that of a sine from -1 to 1.
    static void add(Shape shape, int partial, std::vector<double>& sum) {
        const double n = partial;
        double size = 0;
        switch (shape) {
            case Shape::saw:
                size = std::sqrt(6) / std::numbers::pi / n;
                break;
            case Shape::square:
                size = partial % 2 == 1 ? std::sqrt(8) / std::numbers::pi / n : 0;
                break;
            case Shape::triangle:
                if (partial % 2 == 1)
                    size =
                        std::sqrt(96) / (std::numbers::pi * std::numbers::pi) / (n * n) * (partial % 4 == 1 ? 1 : -1);
                break;
            default:
                size = partial == 1 ? 1 : 0;
        }
        if (size == 0) return;
        for (size_t i = 0; i < kTable; ++i)
            sum[i] += size * std::sin(kTau * double((i * size_t(partial)) % kTable) / double(kTable));
    }

    std::map<int, Table> tables_;
};

// A smooth line through four samples.
double read(const Table& table, double phase) {
    const double at = phase * double(kTable);
    const auto i = size_t(at);
    const double t = at - double(i);
    const double a = table[i], b = table[i + 1], c = table[i + 2], d = table[i + 3];
    const double c1 = (c - a) / 2, c2 = a - (2.5 * b) + (2 * c) - (d / 2), c3 = ((d - a) / 2) + (1.5 * (b - c));
    return (((((c3 * t) + c2) * t) + c1) * t) + b;
}

struct Oscillator {
    const Table* table = nullptr; // none for noise
    double phase = 0;             // 0 to 1
    double step = 0;
    std::array<double, 2> level{}; // left and right
};

struct Voice {
    int key = 0;
    int wait = 0;  // samples until it starts
    int hold = -1; // samples until it ends, or -1 when the end is not known yet
    float level = 0;
    double rise = 0;    // of the attack, up to 1
    double above = 1;   // how much of the way from sustain to the loudest is left
    double release = 1; // shrinks after the end
    double wobble = 0;  // where the vibrato is, 0 to 1
    std::uint32_t random = 1;
    std::vector<Oscillator> parts;
    effects::Sweep low, high;
};

// The factor per sample that makes a sound 60 dB softer in the given time.
double factor(double seconds, int rate) { return std::pow(0.001, 1 / (std::max(seconds, kShortest) * rate)); }

class Designed final : public Instrument {
public:
    Designed(const Design& design, int rate) : design_(design), rate_(rate) {
        voices_.reserve(kMaxVoices);
        double power = 0;
        for (const auto& wave : design.waves) {
            power += wave.level * wave.level;
            if (wave.shape != Shape::noise) tables_[wave.shape] = Waves::of(wave.shape);
        }
        scale_ = power > 0 ? 1 / std::sqrt(power) : 0;
        attack_ = 1 / (std::max(design.attack, kSoonest) * rate);
        decay_ = factor(design.decay, rate);
        release_ = factor(design.release, rate);
    }

    void noteOn(int offset, int key, int velocity) override {
        if (voices_.size() == kMaxVoices) voices_.erase(voices_.begin()); // the oldest
        Voice voice;
        voice.key = key;
        voice.wait = offset;
        voice.level = kLevel * float(std::pow(velocity / 127.0, 1.5));
        voice.random = 0x9E3779B9U + std::uint32_t(key); // the same music always sounds the same
        const double hertz = 440 * std::pow(2, (key - 69) / 12.0);
        for (const auto& wave : design_.waves) {
            const double level = wave.level * scale_;
            if (wave.shape == Shape::noise) {
                voice.parts.push_back({nullptr, 0, 0, {level, level}});
                continue;
            }
            const auto add = [&](double cents, double phase, std::array<double, 2> levels) {
                const double pitch = hertz * std::pow(2, wave.octave + (cents / 1200));
                const double highest = pitch * std::pow(2, design_.vibratoCents / 1200);
                const double fits = rate_ * 0.48 / highest;
                if (fits < 1) return; // too high for the sample rate
                const auto& table = tables_.at(wave.shape)->with(int(std::min(fits, double(kMostPartials))));
                voice.parts.push_back({&table, phase, pitch / rate_, levels});
            };
            if (wave.detune > 0) {
                // One a little to the left, the other to the right, as loud together as one.
                const double strong = level * 0.9, weak = level * std::sqrt(1 - (0.9 * 0.9));
                add(-wave.detune, 0, {strong, weak});
                add(wave.detune, 0.31, {weak, strong});
            } else {
                add(0, 0, {level, level});
            }
        }
        if (design_.lowpass) voice.low.set(design_.lowpass->hertz, design_.lowpass->sharp, rate_);
        if (design_.highpass) voice.high.set(design_.highpass->hertz, design_.highpass->sharp, rate_);
        voices_.push_back(std::move(voice));
    }

    void noteOff(int offset, int key) override {
        for (auto& voice : voices_)
            if (voice.key == key && voice.hold < 0) {
                voice.hold = voice.wait > 0 ? std::max(offset, voice.wait + 1) : offset;
                return;
            }
    }

    void render(float* left, float* right, int frames) override {
        std::fill_n(left, frames, 0.0F);
        std::fill_n(right, frames, 0.0F);
        for (auto& voice : voices_) play(voice, left, right, frames);
        std::erase_if(voices_, [&](const Voice& voice) {
            return voice.release < kSilent || (voice.rise >= 1 && design_.sustain + voice.above < kSilent);
        });
    }

    void silence() override { voices_.clear(); }

private:
    void play(Voice& voice, float* left, float* right, int frames) const {
        const int start = std::min(voice.wait, frames);
        const double turn = design_.vibratoHertz / rate_;
        for (int i = start; i < frames; ++i) {
            double bend = 1;
            if (design_.vibratoCents > 0) {
                // A straight line is close enough to 2^x here.
                bend = 1 + (std::sin(kTau * voice.wobble) * design_.vibratoCents * std::numbers::ln2 / 1200);
                voice.wobble += turn;
                if (voice.wobble >= 1) voice.wobble -= 1;
            }
            double l = 0, r = 0;
            for (auto& part : voice.parts) {
                double value = 0;
                if (part.table != nullptr) {
                    value = read(*part.table, part.phase);
                    part.phase += part.step * bend;
                    if (part.phase >= 1) part.phase -= 1;
                } else {
                    voice.random ^= voice.random << 13U;
                    voice.random ^= voice.random >> 17U;
                    voice.random ^= voice.random << 5U;
                    // As strong as the other waves: the power of steady noise is 1/3, of a sine 1/2.
                    value = ((double(voice.random) / 2147483648.0) - 1) * 1.2247448713915890;
                }
                l += value * part.level[0];
                r += value * part.level[1];
            }
            if (design_.lowpass) {
                l = voice.low.low(0, l);
                r = voice.low.low(1, r);
            }
            if (design_.highpass) {
                l = voice.high.high(0, l);
                r = voice.high.high(1, r);
            }
            const double shape = voice.rise * (design_.sustain + ((1 - design_.sustain) * voice.above));
            if (voice.rise < 1) voice.rise = std::min(1.0, voice.rise + attack_);
            else voice.above *= decay_;
            if (voice.hold >= 0 && i >= voice.hold) voice.release *= release_;
            const auto gain = float(shape * voice.release) * voice.level;
            left[i] += float(l) * gain;
            right[i] += float(r) * gain;
        }
        voice.wait -= start;
        if (voice.hold >= 0) voice.hold = std::max(0, voice.hold - frames);
    }

    Design design_;
    int rate_;
    double scale_ = 1, attack_ = 1, decay_ = 0, release_ = 1;
    std::map<Shape, std::shared_ptr<const Waves>> tables_;
    std::vector<Voice> voices_;
};

} // namespace

std::unique_ptr<Instrument> makeDesigned(const Design& design, int rate) {
    return std::make_unique<Designed>(design, rate);
}

} // namespace musica::voices
