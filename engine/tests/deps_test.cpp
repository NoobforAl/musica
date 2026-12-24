// Proves that each third-party library works for the job Muse chose it for.
// See docs/dependencies.md.
#define DOCTEST_CONFIG_IMPLEMENT_WITH_MAIN
#include <doctest/doctest.h>

#include <miniaudio.h>
#include <nlohmann/json.hpp>
#include <sfizz.h>

#include <cmath>
#include <filesystem>
#include <memory>
#include <string>
#include <vector>

namespace {

constexpr int kRate = 48000;
constexpr int kBlock = 256;

// Plays one note on a built-in sine sound and returns one second of it.
std::vector<float> playNote(int key) {
    std::unique_ptr<sfizz_synth_t, decltype(&sfizz_free)> synth(sfizz_create_synth(), &sfizz_free);
    REQUIRE(synth);
    sfizz_set_sample_rate(synth.get(), kRate);
    sfizz_set_samples_per_block(synth.get(), kBlock);
    REQUIRE(sfizz_load_string(synth.get(), "test.sfz", "<region> sample=*sine"));
    REQUIRE(sfizz_get_num_regions(synth.get()) == 1);

    sfizz_send_note_on(synth.get(), 0, key, 100);
    std::vector<float> out;
    std::vector<float> left(kBlock), right(kBlock);
    while (out.size() < kRate) {
        float* channels[] = {left.data(), right.data()};
        sfizz_render_block(synth.get(), channels, 2, kBlock);
        out.insert(out.end(), left.begin(), left.end());
    }
    out.resize(kRate);
    return out;
}

// Counts how often the wave rises through zero in one second: its frequency.
int frequency(const std::vector<float>& wave) {
    int n = 0;
    for (size_t i = 1; i < wave.size(); ++i) n += wave[i - 1] < 0 && wave[i] >= 0;
    return n;
}

} // namespace

TEST_CASE("nlohmann/json reads a plan") {
    const auto plan = nlohmann::json::parse(R"({"events":[{"key":69,"start":0}]})");
    CHECK(plan["events"][0]["key"] == 69);
    CHECK_THROWS(static_cast<void>(nlohmann::json::parse("{broken")));
}

TEST_CASE("sfizz plays the right pitch") {
    CHECK(std::abs(frequency(playNote(69)) - 440) <= 2); // A4
    CHECK(std::abs(frequency(playNote(57)) - 220) <= 2); // A3
}

TEST_CASE("miniaudio writes a WAV file and reads it back") {
    const auto wave = playNote(69);
    const auto path = std::filesystem::temp_directory_path() / "muse-deps-test.wav";
    const std::string file = path.string();

    auto config = ma_encoder_config_init(ma_encoding_format_wav, ma_format_f32, 1, kRate);
    ma_encoder encoder;
    REQUIRE(ma_encoder_init_file(file.c_str(), &config, &encoder) == MA_SUCCESS);
    ma_uint64 done = 0;
    CHECK(ma_encoder_write_pcm_frames(&encoder, wave.data(), wave.size(), &done) == MA_SUCCESS);
    ma_encoder_uninit(&encoder);
    CHECK(done == wave.size());

    auto readConfig = ma_decoder_config_init(ma_format_f32, 1, kRate);
    ma_decoder decoder;
    REQUIRE(ma_decoder_init_file(file.c_str(), &readConfig, &decoder) == MA_SUCCESS);
    std::vector<float> back(wave.size());
    ma_decoder_read_pcm_frames(&decoder, back.data(), back.size(), &done);
    ma_decoder_uninit(&decoder);
    std::filesystem::remove(path);
    CHECK(done == wave.size());
    CHECK(back == wave);
}

TEST_CASE("miniaudio opens an audio device") {
    // The null device needs no sound card, so this also works in CI.
    ma_backend backend = ma_backend_null;
    ma_context context;
    REQUIRE(ma_context_init(&backend, 1, nullptr, &context) == MA_SUCCESS);
    auto config = ma_device_config_init(ma_device_type_playback);
    config.playback.format = ma_format_f32;
    config.playback.channels = 2;
    config.sampleRate = kRate;
    config.dataCallback = [](ma_device*, void*, const void*, ma_uint32) {};
    ma_device device;
    REQUIRE(ma_device_init(&context, &config, &device) == MA_SUCCESS);
    CHECK(ma_device_start(&device) == MA_SUCCESS);
    ma_device_uninit(&device);
    ma_context_uninit(&context);
}
