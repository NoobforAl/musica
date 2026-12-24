cmake_minimum_required(VERSION 3.28)
project(muse_engine VERSION 0.0.0 LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_CXX_SCAN_FOR_MODULES OFF) # not used, and needs an extra tool on Linux

option(MUSE_TESTS "Build the engine tests" ON)

include(cmake/dependencies.cmake)

add_library(muse_media STATIC src/media/audio_file.cpp)
target_include_directories(muse_media PUBLIC src)
target_link_libraries(muse_media PRIVATE muse_ffmpeg)

add_executable(muse-engine src/main.cpp)
target_compile_definitions(muse-engine PRIVATE MUSE_ENGINE_VERSION="${PROJECT_VERSION}-dev")
target_link_libraries(muse-engine PRIVATE muse_media)
muse_copy_ffmpeg(muse-engine)

if(MUSE_TESTS)
    enable_testing()
    include(Catch)
    add_executable(muse-tests tests/libraries_test.cpp tests/audio_file_test.cpp)
    target_link_libraries(muse-tests PRIVATE
        muse_media muse_miniaudio sfizz::static nlohmann_json::nlohmann_json Catch2::Catch2WithMain)
    muse_copy_ffmpeg(muse-tests)
    catch_discover_tests(muse-tests)
endif()
