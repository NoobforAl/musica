// Proves that each sound library works, and works well, for the job Musica chose it for.
// See docs/dependencies.md.
#include "signal.h"

#include <catch2/benchmark/catch_benchmark.hpp>
#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <catch2/matchers/catch_matchers_floating_point.hpp>

#include <miniaudio.h>
#include <nlohmann/json.hpp>
#include <sfizz.h>

#include <atomic>
#include <chrono>
#include <filesystem>
#include <memory>
#include <string>
#include <thread>
#include <vector>

using Catch::Matchers::WithinAbs;

namespace {

constexpr int kRate = 48000;
constexpr int kBlock = 256;

using Synth = std::unique_ptr<sfizz_synth_t, decltype(&sfizz_free)>;

Synth load(const std::string& sfz, const std::filesystem::path& folder = {}) {
    Synth synth(sfizz_create_synth(), &sfizz_free);
    REQUIRE(synth);
    sfizz_set_sample_rate(synth.get(), kRate);
    sfizz_set_samples_per_block(synth.get(), kBlock);
    REQUIRE(sfizz_load_string(synth.get(), (folder / "test.sfz").string().c_str(), sfz.c_str()));
    REQUIRE(sfizz_get_num_regions(synth.get()) > 0);
    // Wait for samples instead of dropping them: the same music must always sound the same.
    sfizz_enable_freewheeling(synth.get());
    return synth;
}

std::vector<float> render(sfizz_synth_t* synth, size_t frames) {
    std::vector<float> out, left(kBlock), right(kBlock);
    while (out.size() < frames) {
        float* channels[] = {left.data(), right.data()};
        sfizz_render_block(synth, channels, 2, kBlock);
        out.insert(out.end(), left.begin(), left.end());
    }
    out.resize(frames);
    return out;
}

// One second of a held note, without its first moments.
std::vector<float> note(sfizz_synth_t* synth, int key) {
    sfizz_send_note_on(synth, 0, key, 100);
    render(synth, kRate / 10);
    return render(synth, kRate);
}

double hertz(int key) { return 440 * std::pow(2, (key - 69) / 12.0); }

void writeWav(const std::filesystem::path& path, const std::vector<float>& wave) {
    auto config = ma_encoder_config_init(ma_encoding_format_wav, ma_format_f32, 1, kRate);
    ma_encoder encoder;
    REQUIRE(ma_encoder_init_file(path.string().c_str(), &config, &encoder) == MA_SUCCESS);
    ma_uint64 done = 0;
    CHECK(ma_encoder_write_pcm_frames(&encoder, wave.data(), wave.size(), &done) == MA_SUCCESS);
    ma_encoder_uninit(&encoder);
    CHECK(done == wave.size());
}

} // namespace

TEST_CASE("json reads a plan", "[json]") {
    const auto plan = nlohmann::json::parse(R"({"events":[{"key":69,"start":0}]})");
    CHECK(plan["events"][0]["key"] == 69);
    CHECK_THROWS(static_cast<void>(nlohmann::json::parse("{broken")));
}

TEST_CASE("sfizz is in tune and clean", "[sfizz]") {
    const int key = GENERATE(40, 57, 69, 88); // E2 to E6
    const auto wave = note(load("<region> sample=*sine").get(), key);
    CAPTURE(key);
    CHECK_THAT(test::cents(test::pitch(wave, kRate), hertz(key)), WithinAbs(0, 0.5));
    CHECK(test::noise(wave, hertz(key), kRate) < -90);
}

TEST_CASE("sfizz keeps a recording clean when it changes its pitch", "[sfizz]") {
    const auto folder = std::filesystem::temp_directory_path() / "musica-sfizz-test";
    std::filesystem::create_directories(folder);
    writeWav(folder / "a4.wav", test::sine(440, kRate, 3));
    const std::string sfz = "<region> sample=a4.wav pitch_keycenter=69 lokey=0 hikey=127 sample_quality=3";
    const int key = GENERATE(64, 69, 76); // down a fourth, unchanged, up a fifth
    const auto wave = note(load(sfz, folder).get(), key);
    CAPTURE(key);
    CHECK_THAT(test::cents(test::pitch(wave, kRate), hertz(key)), WithinAbs(0, 0.5));
    CHECK(test::noise(wave, hertz(key), kRate) < -60);
}

TEST_CASE("sfizz gives the same sound every time", "[sfizz]") {
    const auto once = [] { return note(load("<region> sample=*saw ampeg_attack=0.05 cutoff=2000").get(), 60); };
    CHECK(once() == once());
}

TEST_CASE("miniaudio writes a WAV file and reads it back", "[miniaudio]") {
    const auto wave = test::sine(440, kRate, 1);
    const auto path = std::filesystem::temp_directory_path() / "musica-miniaudio-test.wav";
    writeWav(path, wave);
    auto config = ma_decoder_config_init(ma_format_f32, 1, kRate);
    ma_decoder decoder;
    REQUIRE(ma_decoder_init_file(path.string().c_str(), &config, &decoder) == MA_SUCCESS);
    std::vector<float> back(wave.size());
    ma_uint64 done = 0;
    ma_decoder_read_pcm_frames(&decoder, back.data(), back.size(), &done);
    ma_decoder_uninit(&decoder);
    std::filesystem::remove(path);
    CHECK(done == wave.size());
    CHECK(back == wave);
}

namespace {

// Opens an output, plays silence for a moment, and counts what the device asked for.
unsigned playSilence(const ma_backend* backend) {
    ma_context context;
    REQUIRE(ma_context_init(backend, backend ? 1 : 0, nullptr, &context) == MA_SUCCESS);
    std::atomic<unsigned> frames = 0;
    auto config = ma_device_config_init(ma_device_type_playback);
    config.playback.format = ma_format_f32;
    config.playback.channels = 2;
    config.sampleRate = kRate;
    config.pUserData = &frames;
    config.dataCallback = [](ma_device* device, void*, const void*, ma_uint32 count) {
        *static_cast<std::atomic<unsigned>*>(device->pUserData) += count;
    };
    ma_device device;
    REQUIRE(ma_device_init(&context, &config, &device) == MA_SUCCESS);
    WARN("output: " << ma_get_backend_name(context.backend) << ", " << device.playback.name);
    CHECK(ma_device_start(&device) == MA_SUCCESS);
    std::this_thread::sleep_for(std::chrono::milliseconds(300));
    ma_device_uninit(&device);
    ma_context_uninit(&context);
    return frames;
}

} // namespace

TEST_CASE("miniaudio runs an output device", "[miniaudio]") {
    const ma_backend none = ma_backend_null; // needs no sound card
    CHECK(playSilence(&none) > 0);
}

// Hidden: run with  musica-tests [speakers]
TEST_CASE("miniaudio opens the real speakers", "[.speakers]") { CHECK(playSilence(nullptr) > 0); }

// Hidden: run with  musica-tests [speed]
TEST_CASE("sfizz speed", "[.speed]") {
    auto synth = load("<region> sample=*saw cutoff=2000 ampeg_release=1");
    sfizz_set_num_voices(synth.get(), 64);
    for (int i = 0; i < 64; ++i) sfizz_send_note_on(synth.get(), 0, 36 + i, 90);
    BENCHMARK("one second of 64 notes") { return render(synth.get(), kRate); };
}
