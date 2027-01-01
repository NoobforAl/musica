// Plugins from someone else: exactly in time, and never able to stop the music.
#include <algorithm>
#include <catch2/catch_test_macros.hpp>
#include <catch2/matchers/catch_matchers_floating_point.hpp>
#include <chrono>
#include <cmath>
#include <nlohmann/json.hpp>
#include <sstream>

#include "effects/chain.h"
#include "plugins/plugin.h"
#include "protocol/session.h"
#include "schedule/renderer.h"
#include "signal.h"

using Catch::Matchers::WithinAbs;
using musica::effects::Chain;
using musica::plan::Effect;
using musica::plan::Kind;
using musica::plan::kPerSecond;
using musica::plan::Plan;
using musica::plan::Plugin;
using musica::schedule::kBlock;
using musica::schedule::Renderer;

namespace {

Plugin plugin(const std::string& id, std::vector<Plugin::Param> params = {}) {
    return {"Test", MUSICA_TEST_PLUGINS, id, std::move(params)};
}

Effect effect(const std::string& id, std::vector<Plugin::Param> params = {}) {
    Effect out;
    out.kind = Kind::plugin;
    out.plugin = plugin(id, std::move(params));
    return out;
}

// What a mono sound becomes, and what went wrong.
std::vector<float> through(const Effect& one, std::vector<float> in, std::vector<std::string>* troubles = nullptr) {
    Chain chain({one}, 0.5F, 48000);
    auto right = in;
    for (size_t at = 0; at < in.size(); at += size_t(kBlock))
        chain.run({{in.data() + at, right.data() + at}}, int(std::min(size_t(kBlock), in.size() - at)),
                  std::int64_t(at));
    CHECK(in == right);
    if (troubles) chain.troubles(*troubles);
    return in;
}

double apart(const std::vector<float>& a, const std::vector<float>& b, size_t late = 0) {
    double out = 0;
    for (size_t i = 0; i + late < std::min(a.size(), b.size() + late) && i < b.size(); ++i)
        out = std::max(out, double(std::abs(a[i + late] - b[i])));
    return out;
}

Plan notes() {
    Plan plan;
    plan.length = kPerSecond * 2;
    plan.tracks = {{"A", "organ"}, {"B", "bowed"}};
    plan.tracks[0].fades = {{{0, 0.2F}, {kPerSecond, 1}}};
    plan.notes = {
        {0, kPerSecond, 0, 60, 90}, {kPerSecond / 3, kPerSecond, 1, 67, 100}, {kPerSecond, kPerSecond, 0, 64, 80}};
    return plan;
}

std::vector<float> all(Renderer& renderer) {
    std::vector<float> out, block(size_t(kBlock) * 2);
    while (renderer.block(block.data())) out.insert(out.end(), block.begin(), block.end());
    return out;
}

std::vector<float> all(const Plan& plan) {
    Renderer renderer(plan, 48000);
    return all(renderer);
}

} // namespace

TEST_CASE("a plugin changes the sound as its settings say", "[plugins]") {
    const auto in = test::sine(440, 48000, 0.5, 0.2);
    auto wanted = in;
    for (auto& x : wanted) x *= 0.5F;
    CHECK(apart(through(effect("musica.gain", {{100, 0.5F, {}}}), in), wanted) < 1e-6);
    for (auto& x : wanted) x *= -1;
    CHECK(apart(through(effect("musica.gain", {{100, 0.5F, {}}, {101, 1.3F, {}}}), in), wanted) <
          1e-6); // in whole steps
    // Too much, and what the plugin does not have, does no harm.
    for (size_t i = 0; i < in.size(); ++i) wanted[i] = in[i] * 2;
    CHECK(apart(through(effect("musica.gain", {{100, 99, {}}, {7, 1, {}}}), in), wanted) < 1e-6);
}

TEST_CASE("a setting of a plugin moves in time", "[plugins]") {
    const std::vector<float> in(48000, 0.1F);
    const auto out = through(effect("musica.gain", {{100, 0, {{kPerSecond / 4, 0}, {kPerSecond * 3 / 4, 1}}}}), in);
    CHECK_THAT(out[11000], WithinAbs(0, 1e-6));
    CHECK_THAT(out[24000], WithinAbs(0.05, 0.0003));
    CHECK_THAT(out[40000], WithinAbs(0.1, 1e-6));
}

TEST_CASE("a plugin that needs time does not come late", "[plugins]") {
    const auto plain = notes();
    const auto wanted = all(plain);
    auto plan = plain;
    // The built-in sounds depend very little on where in a block a note begins. The same music
    // 2000 samples later, without any plugin, shows how much.
    for (auto& note : plan.notes) note.start += kPerSecond / 48000 * 2000;
    for (auto& point : plan.tracks[0].fades[0]) point.at += kPerSecond / 48000 * 2000;
    const double usual = apart(all(plan), wanted, 4000);
    CHECK(usual < 1e-4);
    plan = plain;
    plan.tracks[0].effects = {effect("musica.late"), effect("musica.late")};
    CHECK(apart(all(plan), wanted) < 1.5 * usual + 1e-6);
    plan.tracks[0].effects.clear();
    plan.effects = {effect("musica.late")};
    CHECK(apart(all(plan), wanted) < 1.5 * usual + 1e-6);
    // In a player, in a bus, and on everything.
    plan.tracks[0].effects = {effect("musica.late")};
    plan.tracks[0].bus = 0;
    plan.buses.push_back({"Piece"});
    plan.buses[0].effects = {effect("musica.late")};
    CHECK(apart(all(plan), wanted) < 1.5 * usual + 1e-6);
    // From the middle on.
    Renderer one(plain, 48000), other(plan, 48000);
    one.seek(kPerSecond);
    other.seek(kPerSecond);
    CHECK(one.position() == other.position());
    CHECK(apart(all(other), all(one)) < 1e-4);
}

TEST_CASE("a plugin plays notes, exactly in time", "[plugins]") {
    auto plan = notes();
    plan.tracks[1].plugin = plugin("musica.sine");
    plan.tracks[0].gain = 0;
    const auto out = all(plan);
    const auto first = size_t(std::find_if(out.begin(), out.end(), [](float x) { return x != 0; }) - out.begin()) / 2;
    CHECK(first == 16001); // a sine begins with 0
    plan.tracks[1].plugin = plugin("musica.latesine");
    CHECK(apart(all(plan), out) < 1e-3); // MIDI has only 128 steps for how loud a note is
    std::vector<float> left;
    for (size_t i = 0; i < out.size(); i += 2) left.push_back(out[i]);
    CHECK(test::peak(left) > 0.01);
}

TEST_CASE("a bad plugin never stops the music", "[plugins]") {
    const auto in = test::sine(440, 48000, 1, 0.2);
    musica::plugins::Plugin::patience(std::chrono::milliseconds(300));
    for (const auto& [id, word] : std::vector<std::pair<std::string, std::string>>{{"musica.crash", "crashed"},
                                                                                   {"musica.hang", "does not answer"},
                                                                                   {"musica.broken", "broken sound"},
                                                                                   {"musica.refuse", "does not start"},
                                                                                   {"musica.bomb", "crashed while"},
                                                                                   {"musica.sine", "instrument"},
                                                                                   {"nobody", "not in its file"}}) {
        INFO(id);
        std::vector<std::string> troubles;
        CHECK(apart(through(effect(id), in, &troubles), in) < 1e-6);
        REQUIRE(troubles.size() == 1);
        CHECK(troubles[0].find(word) != std::string::npos);
    }
    auto missing = effect("musica.gain");
    if (missing.plugin) missing.plugin->file += ".gone";
    std::vector<std::string> troubles;
    CHECK(apart(through(missing, in, &troubles), in) < 1e-6);
    CHECK(troubles.size() == 1);
    musica::plugins::Plugin::patience(std::chrono::seconds(10));
}

TEST_CASE("an instrument without its plugin has another sound", "[plugins]") {
    auto plan = notes();
    const auto wanted = all(plan);
    plan.tracks[1].plugin = plugin("musica.refuse");
    plan.tracks[0].plugin = plugin("musica.bomb");
    Renderer renderer(plan, 48000);
    CHECK(renderer.troubles().size() == 2);
    CHECK(all(renderer) == wanted);
    CHECK(renderer.troubles().empty()); // told once
}

TEST_CASE("too many plugins are refused", "[plugins]") {
    auto plan = notes();
    plan.effects.assign(16, effect("musica.gain"));
    plan.tracks[0].effects = plan.tracks[1].effects = plan.effects;
    CHECK_THROWS(Renderer(plan, 48000));
}

TEST_CASE("musica hears about a plugin that fails", "[plugins]") {
    const auto plan = R"({"version": 3, "length": 705600000, "gain": 1, "room": {"seconds": 0, "amount": 0},
        "tracks": [{"name": "A", "synth": "organ"}], "notes": [{"start": 0, "length": 705600000, "track": 0, "key": 60, "velocity": 90}],
        "effects": [{"kind": "plugin", "plugin": {"name": "Test", "file": ")" +
                      nlohmann::json(MUSICA_TEST_PLUGINS).dump().substr(1);
    std::istringstream in(R"({"type": "hello", "protocol": 1})"
                          "\n"
                          R"({"type": "load", "plan": )" +
                          [&] {
                              auto one = plan;
                              std::erase(one, '\n');
                              return one;
                          }() +
                          R"(, "id": "musica.crash"}}]}})"
                          "\n"
                          R"({"type": "render"})"
                          "\n");
    std::ostringstream out;
    CHECK(musica::protocol::serve(in, out, "test") == 0);
    INFO(out.str());
    CHECK(out.str().find("The plugin Test crashed") != std::string::npos);
    CHECK(out.str().find("Plugins like to talk") == std::string::npos);
}
