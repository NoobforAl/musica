// Opens ONNX Runtime, for the programs that run a model.
#pragma once

#define ORT_API_MANUAL_INIT // the library is opened by hand, not when the program starts
#include <onnxruntime_cxx_api.h>

#include <filesystem>

namespace musica::listen {

// A model that is ready to answer.
struct Runtime {
    Ort::Env env{nullptr};
    Ort::Session session{nullptr};

    // The folder has ONNX Runtime. Throws std::runtime_error if it is missing or does not start.
    Runtime(const std::filesystem::path& folder, const std::filesystem::path& model, unsigned mostThreads);
};

} // namespace musica::listen
