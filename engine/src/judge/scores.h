// Asks Audiobox Aesthetics, a model by Meta, how a sound would be judged by people.
#pragma once

#include <array>
#include <filesystem>
#include <memory>
#include <vector>

namespace musica::listen {
struct Runtime;
}

namespace musica::judge {

constexpr int kHeard = 16000; // samples per second that the model hears: nothing above 8,000 Hz

// Enjoyment, usefulness, complexity and quality, each from about 1 to 10.
using Scores = std::array<double, 4>;

class Judge {
public:
    // The folder has ONNX Runtime. Throws std::runtime_error if it or the model does not work.
    Judge(const std::filesystem::path& folder, const std::filesystem::path& model);
    Judge(const Judge&) = delete;
    Judge& operator=(const Judge&) = delete;
    ~Judge();

    // Listens to one channel of sound with kHeard samples per second.
    Scores hear(const std::vector<float>& sound);

private:
    std::unique_ptr<listen::Runtime> runtime_;
};

} // namespace musica::judge
