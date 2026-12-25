// The conversation with the musica command, including one that goes wrong.
#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <cmath>
#include <nlohmann/json.hpp>
#include <sstream>
#include <vector>

#include "output/volume.h"
#include "protocol/session.h"

namespace {

struct Talk {
    int code = 0;
    std::vector<nlohmann::json> answers;
};

Talk talk(const std::string& messages) {
    std::istringstream in(messages);
    std::ostringstream out;
    Talk result;
    result.code = musica::protocol::serve(in, out, "test");
    std::istringstream lines(out.str());
    for (std::string line; std::getline(lines, line);) result.answers.push_back(nlohmann::json::parse(line));
    return result;
}

const std::string kHello = "{\"type\":\"hello\",\"protocol\":1}\n";
const std::string kLoad = R"({"type":"load","plan":{"version":3,"length":7056000,"tracks":[{}],"notes":[]}})"
                          "\n";

} // namespace

TEST_CASE("a good conversation", "[protocol]") {
    const auto got =
        talk(kHello + kLoad + "{\"type\":\"play\",\"speakers\":false}\n{\"type\":\"stop\"}\n{\"type\":\"quit\"}\n");
    CHECK(got.code == 0);
    REQUIRE(got.answers.size() >= 4);
    CHECK(got.answers[0]["plan"] == 3);
    CHECK(got.answers[1]["type"] == "loaded");
    CHECK(got.answers.back()["type"] == "stopped");
}

TEST_CASE("the volume can change before and while the music plays", "[protocol]") {
    const auto got = talk(kHello + "{\"type\":\"volume\",\"volume\":0.2}\n" + kLoad +
                          "{\"type\":\"play\",\"speakers\":false}\n{\"type\":\"volume\",\"volume\":0}\n"
                          "{\"type\":\"volume\",\"volume\":1.5}\n{\"type\":\"stop\"}\n");
    CHECK(got.code == 0);
    int errors = 0;
    for (const auto& answer : got.answers) errors += answer["type"] == "error" ? 1 : 0;
    CHECK(errors == 1); // only for 1.5
    CHECK(got.answers.back()["type"] == "stopped");
}

TEST_CASE("the volume changes without a click", "[protocol]") {
    musica::output::Volume volume(1);
    std::vector<float> sound(9600, 0.5F);
    volume.apply(sound.data(), 100);
    CHECK(sound[199] == 0.5F);
    volume.set(0.25F);
    volume.apply(sound.data() + 200, 4700);
    CHECK(std::abs(sound.back() - 0.125F) < 1e-6F);
    for (size_t i = 2; i < sound.size(); ++i) CHECK(std::abs(sound[i] - sound[i - 2]) < 0.001F);
}

TEST_CASE("the end of the input ends the engine", "[protocol]") {
    CHECK(talk(kHello + kLoad + "{\"type\":\"play\",\"speakers\":false}\n").code == 0);
}

TEST_CASE("a broken conversation stops with a reason", "[protocol]") {
    const std::string text = GENERATE(as<std::string>{}, "{\"type\":\"hello\",\"protocol\":2}\n",
                                      "{\"type\":\"quit\"}\n", "garbage\n", "{\"type\":\"hel\n", "\n");
    const auto got = talk(text);
    CAPTURE(text);
    CHECK(got.code == 1);
    REQUIRE(got.answers.size() == 1);
    CHECK(got.answers[0]["type"] == "error");
    CHECK(got.answers[0]["fatal"] == true);
}

TEST_CASE("a wrong request does not stop the engine", "[protocol]") {
    const std::string text =
        GENERATE(as<std::string>{}, "{\"type\":\"play\"}", "{\"type\":\"render\",\"file\":\"x.wav\"}", "[]", "4",
                 "{\"type\":\"load\",\"plan\":{\"version\":9}}", "{\"type\":\"load\"}", "{\"type\":7}");
    const auto got = talk(kHello + text + "\n" + kLoad);
    CAPTURE(text);
    CHECK(got.code == 0);
    REQUIRE(got.answers.size() == 3);
    CHECK(got.answers[1]["fatal"] == false);
    CHECK(got.answers[2]["type"] == "loaded");
}
