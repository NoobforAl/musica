#include "listen/model.h"

#include <algorithm>
#include <array>
#include <cmath>
#include <stdexcept>

#include "listen/runtime.h"

namespace musica::listen {

Model::Model(const std::filesystem::path& folder) {
    if (!std::filesystem::exists(folder / "basic-pitch.onnx"))
        throw std::runtime_error("basic-pitch.onnx is missing. Install Musica again");
    runtime_ = std::make_unique<Runtime>(folder, folder / "basic-pitch.onnx", 4); // more threads do not make it faster
}

Model::~Model() = default;

// Like inference.py of Basic Pitch 0.4.0 (Copyright 2022 Spotify AB, Apache-2.0): windows that
// overlap, of which only the middle is used, because the model is less sure at the edges.
Heard Model::hear(const std::vector<float>& sound) {
    constexpr int kEdge = 15; // frames
    constexpr size_t kStep = kWindow - size_t{2} * kEdge * kHop;
    constexpr size_t kBefore = size_t{kEdge} * kHop; // silence, so that the start is no edge
    constexpr std::array<int64_t, 3> kShape = {1, kWindow, 1};
    const std::array<const char*, 1> in = {"serving_default_input_2:0"};
    const std::array<const char*, 2> out = {"StatefulPartitionedCall:1", "StatefulPartitionedCall:2"};
    const auto memory = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);

    const size_t frames = sound.size() * (kRate / kHop) / kRate;
    Heard heard;
    heard.sounding.reserve((frames + kWindowFrames) * kKeys);
    heard.starting.reserve((frames + kWindowFrames) * kKeys);
    std::vector<float> window(kWindow);
    for (size_t from = 0; from < sound.size() + kBefore; from += kStep) {
        for (size_t i = 0; i < window.size(); ++i) {
            const size_t place = from + i;
            window[i] = place >= kBefore && place - kBefore < sound.size() ? sound[place - kBefore] : 0.0F;
        }
        const auto input = Ort::Value::CreateTensor<float>(memory, window.data(), window.size(), kShape.data(), 3);
        const auto answer = runtime_->session.Run(Ort::RunOptions{nullptr}, in.data(), &input, 1, out.data(), 2);
        const auto keep = [&](const Ort::Value& value, std::vector<float>& to) {
            if (value.GetTensorTypeAndShapeInfo().GetElementCount() != size_t{kWindowFrames} * kKeys)
                throw std::runtime_error("basic-pitch.onnx is another model. Install Musica again");
            const float* numbers = value.GetTensorData<float>();
            for (int i = kEdge * kKeys; i < (kWindowFrames - kEdge) * kKeys; ++i)
                to.push_back(std::isfinite(numbers[i]) ? numbers[i] : 0.0F);
        };
        keep(answer[0], heard.sounding);
        keep(answer[1], heard.starting);
    }
    const size_t size = std::min(heard.sounding.size(), frames * kKeys);
    heard.sounding.resize(size);
    heard.starting.resize(size);
    return heard;
}

} // namespace musica::listen
