#include "judge/scores.h"

#include <algorithm>
#include <cmath>
#include <stdexcept>
#include <string>

#include "listen/runtime.h"

namespace musica::judge {

Judge::Judge(const std::filesystem::path& folder, const std::filesystem::path& model) {
    try {
        runtime_ = std::make_unique<listen::Runtime>(folder, model, 6);
    } catch (const Ort::Exception& error) {
        throw std::runtime_error("the model of the judge does not start. It may be damaged: get it again (" +
                                 std::string(error.what()) + ")");
    }
}

Judge::~Judge() = default;

// Like the package of Meta: windows of 10 seconds side by side, the last one filled with silence,
// and each counts as much as it has sound.
Scores Judge::hear(const std::vector<float>& sound) {
    constexpr size_t kWindow = size_t{10} * kHeard;
    constexpr std::array<int64_t, 2> kShape = {1, int64_t(kWindow)};
    const std::array<const char*, 2> in = {"wav", "mask"};
    const std::array<const char*, 1> out = {"scores"};
    const auto memory = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);

    Scores sum{};
    std::vector<float> window(kWindow);
    const auto real = std::make_unique<bool[]>(kWindow);
    for (size_t from = 0; from < sound.size(); from += kWindow) {
        const size_t size = std::min(kWindow, sound.size() - from);
        std::fill(std::copy_n(sound.begin() + std::ptrdiff_t(from), size, window.begin()), window.end(), 0.0F);
        for (size_t i = 0; i < kWindow; ++i) real[i] = i < size;
        const std::array<Ort::Value, 2> input = {
            Ort::Value::CreateTensor<float>(memory, window.data(), kWindow, kShape.data(), kShape.size()),
            Ort::Value::CreateTensor<bool>(memory, real.get(), kWindow, kShape.data(), kShape.size())};
        const auto answer = runtime_->session.Run(Ort::RunOptions{nullptr}, in.data(), input.data(), 2, out.data(), 1);
        if (answer[0].GetTensorTypeAndShapeInfo().GetElementCount() != sum.size())
            throw std::runtime_error("this is another model than that of the judge");
        const float* numbers = answer[0].GetTensorData<float>();
        for (size_t i = 0; i < sum.size(); ++i) {
            if (!std::isfinite(numbers[i])) throw std::runtime_error("the judge gave no answer");
            sum[i] += double(numbers[i]) * double(size) / double(sound.size());
        }
    }
    return sum;
}

} // namespace musica::judge
