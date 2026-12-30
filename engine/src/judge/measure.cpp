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

// Counts waves that jump. The start of a drum jumps too, but then the sound goes on to be rough.
// A click is alone: both before and after it the wave is much smoother.
int clicks(const std::vector<float>& x) {
    constexpr size_t kNear = 16;           // samples that the click itself may take
    constexpr size_t kAround = 144;        // 3 ms
    constexpr double kAlone = 14;          // times rougher than what is around it
    constexpr double kAudible = 0.04;      // smaller jumps are hidden by the music, and a hard start of a note is one
    constexpr size_t kApart = kRate / 100; // two jumps nearer than this are one click
    if (x.size() < 2 * (kNear + kAround) + 4) return 0;
    std::vector<double> rough(x.size()); // what a smooth wave has almost nothing of
    std::vector<double> sum(x.size() + 1);
    for (size_t i = 0; i < x.size(); ++i) {
        if (i >= 3) rough[i] = double(x[i]) - 3.0 * x[i - 1] + 3.0 * x[i - 2] - x[i - 3];
        sum[i + 1] = sum[i] + rough[i] * rough[i];
    }
    int found = 0;
    size_t free = 0;
    for (size_t i = kNear + kAround; i + kNear + kAround < x.size(); ++i) {
        const double jump = std::abs(rough[i]);
        if (jump < kAudible || i < free) continue;
        const double before = sum[i - kNear] - sum[i - kNear - kAround];
        const double after = sum[i + kNear + kAround] - sum[i + kNear];
        if (jump > kAlone * std::sqrt(std::max(std::max(before, after), 0.0) / double(kAround))) {
            ++found;
            free = i + kApart;
        }
    }
    return found;
}

struct Spectrum {
    std::vector<double> mean;              // power of each frequency
    std::vector<std::vector<float>> times; // and of each block, without those that are silent
};

Spectrum spectrum(const std::vector<float>& x) {
    static const Fourier fourier;
    Spectrum s{std::vector<double>(kBlock / 2), {}};
    std::vector<Complex> block(kBlock);
    // A long piece is only looked at here and there: 6,000 blocks are enough for every number.
    const size_t step = std::max(kBlock / 2, x.size() / 6000);
    for (size_t from = 0; from + kBlock <= x.size(); from += step) {
        double power = 0;
        for (size_t i = 0; i < kBlock; ++i) {
            const double v = x[from + i];
            power += v * v;
            block[i] = v * (0.5 - 0.5 * std::cos(2 * std::numbers::pi * double(i) / double(kBlock)));
        }
        if (power / double(kBlock) < kNothing) continue;
        fourier.run(block);
        auto& now = s.times.emplace_back(kBlock / 2);
        for (size_t k = 0; k < now.size(); ++k) {
            now[k] = float(std::norm(block[k]) / (0.375 * double(kBlock) * double(kBlock) / 2)); // 0.375: the window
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
// middle one of the neighbours counts.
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
    // The least tenth of steady noise is this much below its middle.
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
    const size_t frames = sound.frames(), channels = size_t(sound.channels);
    std::vector<float> both(frames * 2);
    for (size_t i = 0; i < frames; ++i) {
        for (size_t c = 0; c < channels; ++c) { // broken numbers would spoil everything
            float& x = sound.samples[i * channels + c];
            x = std::isfinite(x) ? std::clamp(x, -8.0F, 8.0F) : 0.0F;
        }
        both[i * 2] = sound.samples[i * channels];
        both[i * 2 + 1] = sound.samples[i * channels + std::min<size_t>(1, channels - 1)];
    }
    effects::Loudness meter(kRate);
    for (size_t at = 0; at < frames; at += kRate) meter.hear(&both[at * 2], int(std::min<size_t>(kRate, frames - at)));
    Measured m;
    m.peak = meter.peak();
    const double loud = meter.whole();
    if (!(loud > kSilence)) return m;
    m.loudness = loud;

    const auto gain = float(std::pow(10, (kEqual - loud) / 20));
    for (float& x : sound.samples) x *= gain;
    std::vector<float> middle(frames), left(frames), right(frames);
    double same = 0, differs = 0;
    for (size_t i = 0; i < frames; ++i) {
        left[i] = both[i * 2] * gain;
        right[i] = both[i * 2 + 1] * gain;
        middle[i] = (left[i] + right[i]) / 2;
        const double side = (left[i] - right[i]) / 2;
        same += double(middle[i]) * middle[i];
        differs += side * side;
    }
    m.width = differs / std::max(same + differs, 1e-12);
    m.clicks = std::max(clicks(left), clicks(right));
    const Spectrum s = spectrum(left); // not the middle: there, sounds of both sides can disappear
    double music = 0;
    for (const double p : s.mean) music += p;
    m.noise = noise(s, music);
    m.brightness = brightness(s);
    return m;
}

} // namespace musica::judge
