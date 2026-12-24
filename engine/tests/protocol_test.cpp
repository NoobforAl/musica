// The conversation with the muse command, including one that goes wrong.
#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <nlohmann/json.hpp>
#include <sstream>
#include <vector>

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
    result.code = muse::protocol::serve(in, out, "test");
    std::istringstream lines(out.str());
    for (std::string line; std::getline(lines, line);) result.answers.push_back(nlohmann::json::parse(line));
    return result;
}

const std::string kHello = "{\"type\":\"hello\",\"protocol\":1}\n";
const std::string kLoad = R"({"type":"load","plan":{"version":2,"length":7056000,"tracks":[{}],"notes":[]}})"
                          "\n";

} // namespace

TEST_CASE("a good conversation", "[protocol]") {
    const auto got =
        talk(kHello + kLoad + "{\"type\":\"play\",\"speakers\":false}\n{\"type\":\"stop\"}\n{\"type\":\"quit\"}\n");
    CHECK(got.code == 0);
    REQUIRE(got.answers.size() >= 4);
    CHECK(got.answers[0]["plan"] == 2);
    CHECK(got.answers[1]["type"] == "loaded");
    CHECK(got.answers.back()["type"] == "stopped");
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
