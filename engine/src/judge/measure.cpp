#include "judge/measure.h"

#include <algorithm>
#include <array>
#include <cmath>
#include <complex>
#include <numbers>
#include <stdexcept>
#include <vector>

#include "effects/loudness.h"

namespace musica::judge {
namespace {

constexpr double kEqual = -23;    // LUFS, the level of European radio: almost no music gets too high there
constexpr double kSilence = -70;  // LUFS
constexpr size_t kBlock = 2048;   // samples that are turned into frequencies together
constexpr double kNothing = 1e-9; // power of a block without any sound

using Complex = std::complex<double>;

// Turns a block of sound into its frequencies, in x itself (Cooley and Tukey, 1965).
class Fourier {
public:
    Fourier() {
        for (size_t i = 0; i < turns_.size(); ++i)
            turns_[i] = std::polar(1.0, -2 * std::numbers::pi * double(i) / double(kBlock));
    }
    void run(std::vector<Complex>& x) const {
        for (size_t i = 1, k = 0; i < kBlock; ++i) {
            size_t bit = kBlock / 2;
            for (; k & bit; bit /= 2) k ^= bit;
            k ^= bit;
            if (i < k) std::swap(x[i], x[k]);
        }
        for (size_t half = 1; half < kBlock; half *= 2) {
            const size_t step = kBlock / (2 * half);
            for (size_t from = 0; from < kBlock; from += 2 * half) {
                for (size_t k = 0; k < half; ++k) {
                    const Complex a = x[from + k], b = x[from + k + half] * turns_[k * step];
                    x[from + k] = a + b;
                    x[from + k + half] = a - b;
                }
            }
        }
    }

private:
    std::array<Complex, kBlock / 2> turns_;
};

// One side of the sound. With one channel, both sides are the same.
struct Side {
    const media::Audio& sound;
    size_t channel;

    Side(const media::Audio& from, size_t side) : sound(from), channel(std::min(side, size_t(from.channels) - 1)) {}
    double operator[](size_t i) const { return sound.samples[(i * size_t(sound.channels)) + channel]; }
};

// Counts waves that jump. The start of a drum jumps too, but then the sound goes on to be rough.
// A click is alone: both before and after it the wave is much smoother, and there is no other jump
// nearby. Low notes of a synthesizer jump again and again, and that is their sound.
int clicks(const Side& x) {
    constexpr size_t kNear = 16;           // samples that the click itself may take
    constexpr size_t kAround = 144;        // 3 ms
    constexpr double kAlone = 14;          // times rougher than what is around it
    constexpr double kAudible = 0.04;      // smaller jumps are hidden by the music, and a hard start of a note is one
    constexpr size_t kSame = kRate / 1000; // jumps nearer than this are one
    constexpr size_t kApart = kRate / 20;  // the lowest notes jump 20 times a second
    const size_t frames = x.sound.frames();
    if (frames < 2 * (kNear + kAround) + 4) return 0;
    const auto rough = [&](size_t i) { // what a smooth wave has almost nothing of
        return i < 3 ? 0.0 : x[i] - (3 * x[i - 1]) + (3 * x[i - 2]) - x[i - 3];
    };
    const auto power = [&](size_t i) { return rough(i) * rough(i); };
    double before = 0, after = 0;
    for (size_t i = 0; i < kAround; ++i) {
        before += power(i);
        after += power(i + kAround + (2 * kNear) + 1);
    }
    std::vector<size_t> jumps;
    for (size_t i = kNear + kAround; i + kNear + kAround + 1 < frames; ++i) {
        const double jump = std::abs(rough(i));
        if (jump > kAudible && jump > kAlone * std::sqrt(std::max({before, after, 0.0}) / double(kAround)) &&
            (jumps.empty() || i - jumps.back() > kSame))
            jumps.push_back(i);
        before += power(i - kNear) - power(i - kNear - kAround);
        after += power(i + kNear + kAround + 1) - power(i + kNear + 1);
    }
    int found = 0;
    for (size_t k = 0; k < jumps.size(); ++k) {
        const bool repeats =
            (k > 0 && jumps[k] - jumps[k - 1] < kApart) || (k + 1 < jumps.size() && jumps[k + 1] - jumps[k] < kApart);
        if (!repeats) ++found;
    }
    return found;
}

struct Spectrum {
    std::vector<double> mean;              // power of each frequency
    std::vector<std::vector<float>> times; // and of each block, without those that are silent
};

// The mean of both sides.
Spectrum spectrum(const Side& left, const Side& right) {
    static const Fourier fourier;
    Spectrum s{std::vector<double>(kBlock / 2), {}};
    std::vector<Complex> block(kBlock);
    const size_t frames = left.sound.frames();
    // A long piece is only looked at here and there: 6,000 blocks are enough for every number.
    const size_t step = std::max(kBlock / 2, frames / 6000);
    for (size_t from = 0; from + kBlock <= frames; from += step) {
        double power = 0;
        for (size_t i = 0; i < kBlock; ++i) {
            const Complex v{left[from + i], right[from + i]}; // both at once
            power += std::norm(v) / 2;
            block[i] = v * (0.5 - 0.5 * std::cos(2 * std::numbers::pi * double(i) / double(kBlock)));
        }
        if (power / double(kBlock) < kNothing) continue;
        fourier.run(block);
        auto& now = s.times.emplace_back(kBlock / 2);
        for (size_t k = 0; k < now.size(); ++k) {
            // The frequency and its mirror together have the power of both sides, twice.
            const double both = (std::norm(block[k]) + std::norm(block[(kBlock - k) % kBlock])) / 4;
            now[k] = float(both / (0.375 * double(kBlock) * double(kBlock) / 2)); // 0.375: the window
            s.mean[k] += now[k];
        }
    }
    for (double& p : s.mean) p /= double(std::max<size_t>(s.times.size(), 1));
    return s;
}

template <class T> T part(std::vector<T>& x, double share) { // the number that this share is below
    const auto at = x.begin() + std::ptrdiff_t(share * double(x.size() - 1));
    std::nth_element(x.begin(), at, x.end());
    return *at;
}

// Noise is what never stops: music leaves every frequency alone now and then, noise does not
// (Martin, 2001). Tones that are held the whole time stand out from their neighbours, so the
// middle one of the neighbours counts. So hum and whistles are not noticed, only hiss.
std::optional<double> noise(const Spectrum& s, double music) {
    constexpr size_t kLeast = 40; // blocks: about a second
    constexpr size_t kNeighbours = 32;
    if (s.times.size() < kLeast) return std::nullopt;
    double power = 0;
    std::vector<float> one(s.times.size());
    for (size_t from = kNeighbours; from + kNeighbours <= kBlock / 2; from += kNeighbours) { // from 750 Hz
        std::vector<float> least(kNeighbours);
        for (size_t k = 0; k < kNeighbours; ++k) {
            for (size_t t = 0; t < one.size(); ++t) one[t] = s.times[t][from + k];
            least[k] = part(one, 0.1);
        }
        power += double(part(least, 0.5)) * double(kNeighbours);
    }
    // The least tenth of steady noise is this much below its mean.
    const double steady = -std::log(0.9);
    return 10 * std::log10(std::max(power / steady, 1e-12) / std::max(music, 1e-12));
}

double brightness(const Spectrum& s) {
    double sum = 0, all = 1e-20;
    for (size_t k = 1; k < s.mean.size(); ++k) {
        const double level = std::sqrt(s.mean[k]);
        sum += level * double(k) * kRate / double(kBlock);
        all += level;
    }
    return sum / all;
}

} // namespace

Measured measure(media::Audio& sound) {
    if (sound.channels < 1 || sound.rate != kRate) throw std::runtime_error("this sound cannot be measured");
    for (float& x : sound.samples) x = std::isfinite(x) ? std::clamp(x, -8.0F, 8.0F) : 0.0F; // or all is spoiled
    const Side left(sound, 0), right(sound, 1);
    const size_t frames = sound.frames();
    effects::Loudness meter(kRate);
    std::vector<float> both;
    // The meter needs 0.4 seconds, so silence follows a shorter sound.
    for (size_t at = 0; at < std::max(frames, size_t{kRate} * 2 / 5); at += kRate / 10) {
        both.assign(size_t{kRate} / 10 * 2, 0.0F);
        const size_t size = at < frames ? std::min(size_t{kRate} / 10, frames - at) : 0;
        for (size_t i = 0; i < size; ++i) {
            both[i * 2] = float(left[at + i]);
            both[(i * 2) + 1] = float(right[at + i]);
        }
        meter.hear(both.data(), int(at + kRate / 10 > frames && frames >= size_t{kRate} * 2 / 5 ? size : kRate / 10));
    }
    Measured m;
    m.peak = meter.peak();
    const double loud = meter.whole();
    if (!(loud > kSilence)) return m;
    m.loudness = loud;

    const auto gain = float(std::pow(10, (kEqual - loud) / 20));
    for (float& x : sound.samples) x *= gain;
    double same = 0, differs = 0;
    for (size_t i = 0; i < frames; ++i) {
        const double middle = (left[i] + right[i]) / 2, side = (left[i] - right[i]) / 2;
        same += middle * middle;
        differs += side * side;
    }
    m.width = differs / std::max(same + differs, 1e-12);
    m.clicks = std::max(clicks(left), clicks(right));
    const Spectrum s = spectrum(left, right);
    double music = 0;
    for (const double p : s.mean) music += p;
    m.noise = noise(s, music);
    m.brightness = brightness(s);
    return m;
}

} // namespace musica::judge
