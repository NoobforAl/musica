#include <sfizz.h>

#include <stdexcept>

#include "voices/instrument.h"

namespace musica::voices {

namespace {

constexpr int kVoices = 128;
// How carefully recordings change pitch, from 1 to 10. A test shows that unwanted sound stays
// 60 dB below the music at 3; the usual 10 takes several times longer.
constexpr int kQuality = 3;

// The controller that starts the noise of a pedal in the SFZ files of Musica: 127 is down and 0
// is up. It is not the usual 64, which would also hold the notes, and they have their length.
constexpr int kPedal = 300;

class Sampler final : public Instrument {
public:
    Sampler(const std::string& sfz, const std::string& text, int rate) : synth_(sfizz_create_synth(), &sfizz_free) {
        if (!synth_) throw std::runtime_error("the sampler did not start");
        sfizz_set_sample_rate(synth_.get(), float(rate));
        sfizz_set_samples_per_block(synth_.get(), kBlock);
        sfizz_set_num_voices(synth_.get(), kVoices);
        const bool loaded = text.empty() ? sfizz_load_file(synth_.get(), sfz.c_str())
                                         : sfizz_load_string(synth_.get(), sfz.c_str(), text.c_str());
        if (!loaded || sfizz_get_num_regions(synth_.get()) == 0)
            throw std::runtime_error("the sound file cannot be used: " + sfz);
        // Wait for samples instead of dropping them: the same music must always sound the same.
        // Playback prepares its sound ahead, so waiting does not interrupt it.
        sfizz_enable_freewheeling(synth_.get());
        sfizz_set_sample_quality(synth_.get(), SFIZZ_PROCESS_FREEWHEELING, kQuality);
    }

    void noteOn(int offset, int key, int velocity) override { sfizz_send_note_on(synth_.get(), offset, key, velocity); }
    void noteOff(int offset, int key) override { sfizz_send_note_off(synth_.get(), offset, key, 0); }
    void pedal(int offset, bool down) override {
        if (down == down_) return; // the recordings take turns, and this would count as one
        down_ = down;
        sfizz_send_cc(synth_.get(), offset, kPedal, down ? 127 : 0);
    }
    void render(float* left, float* right, int frames) override {
        float* channels[] = {left, right};
        sfizz_render_block(synth_.get(), channels, 2, frames);
    }
    void silence() override {
        pedal(0, false);
        sfizz_all_sound_off(synth_.get());
    }

private:
    bool down_ = false;
    std::unique_ptr<sfizz_synth_t, decltype(&sfizz_free)> synth_;
};

} // namespace

std::unique_ptr<Instrument> makeSampler(const std::string& sfz, const std::string& text, int rate) {
    return std::make_unique<Sampler>(sfz, text, rate);
}

} // namespace musica::voices
