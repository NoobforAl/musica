# Third-party libraries for the audio engine, pinned to exact versions.
# Licences and reasons: docs/dependencies.md
include(FetchContent)

# Speakers, reading and writing audio files. MIT-0 or public domain.
FetchContent_Declare(miniaudio
    URL https://github.com/mackron/miniaudio/archive/877ea4a7c2601c7b0f2a44e83dfac42e6470fea6.tar.gz # 0.11.26
    URL_HASH SHA256=b142cefa199ec27cfe77c5da7514d4a82fdc208444dd0abef947efeada14b60d
    SOURCE_SUBDIR do-not-use-its-cmake)

# Plays SFZ instruments. BSD-2-Clause. No release since 1.2.3 (January 2024),
# so this is a commit from 2026-12-23. Its own libraries are pinned below.
FetchContent_Declare(sfizz
    URL https://github.com/sfztools/sfizz/archive/d55c5384341e2b92f0f56e00f3d346438b7647c3.tar.gz
    URL_HASH SHA256=36ebcec012572182ae9e25c32a804ee35794b3cd3e807ca2f70c7bab358d7a06
    EXCLUDE_FROM_ALL)

# Reads the music sent by the Go program. MIT.
FetchContent_Declare(json
    URL https://github.com/nlohmann/json/archive/55f93686c01528224f448c19128836e7df245f72.tar.gz # 3.12.0
    URL_HASH SHA256=67f4cdd9ca930c9c1e130af4a437c7fc98fab77a2846fc2d2a14b4943831f8ef
    EXCLUDE_FROM_ALL)

# sfizz would download these itself by version tag, which its owner could move.
# Fetch the same code by exact commit and checksum, and give it to sfizz.
# When updating sfizz, compare with its cmake/SfizzDeps.cmake and
# external/st_audiofile/CMakeLists.txt.
function(muse_pin_for_sfizz name repo commit sha256)
    FetchContent_Declare(pinned_${name}
        URL https://github.com/${repo}/archive/${commit}.tar.gz
        URL_HASH SHA256=${sha256}
        SOURCE_SUBDIR do-not-use-its-cmake)
    FetchContent_MakeAvailable(pinned_${name})
    string(TOLOWER pinned_${name} lower)
    set(CPM_${name}_SOURCE ${${lower}_SOURCE_DIR} PARENT_SCOPE)
endfunction()
muse_pin_for_sfizz(absl abseil/abseil-cpp # 20260817.0
    2065f4ded0558c6f89fee67c8e5228feb4eb960e
    7f4240fe135c0b0dcdd2efa664f1393b1da7e25031e17560515f452182aa0c5e)
muse_pin_for_sfizz(SIMDE simd-everywhere/simde # 0.8.2
    71fd833d9666141edcd1d3c109a80e228303d8d7
    72b2c14a487560b7eb203795f2c2fead5c7499662e639944cca2a9bb19f09029)
muse_pin_for_sfizz(pugixml zeux/pugixml # 1.15
    ee86beb30e4973f5feffe3ce63bfa4fbadf72f38
    51c102d4187fac99daa38af281b0772c5e6c586f65004cdc63f8f2e011a21492)
muse_pin_for_sfizz(WavPack dbry/WavPack # 5.9.0
    5803634a030e2a11dba602ba057b89cc34486c67
    4edfbb4e79815f4f45ecbde7125fde2bd8f5dbdb9b050c17d4f35cfd0549c62d)
muse_pin_for_sfizz(dr_libs mackron/dr_libs # commit used by sfizz
    e4a7765e598e9e54dc0f520b7e4416359bee80cc
    605b811a714e1e98717f6986dc9afe3b8fb65399b3b471e5e3ac41bd16fa05d3)
muse_pin_for_sfizz(libaiff sfztools/libaiff # commit used by sfizz
    78864a4a2e769e426be8cfd78ae7f5f72e236c33
    a0db06448a9cf8de4df08f40d7ad7169c73e97b78a4477feb31dfbd2662277df)

set(SFIZZ_JACK OFF CACHE BOOL "" FORCE)
set(SFIZZ_RENDER OFF CACHE BOOL "" FORCE)
set(SFIZZ_UNRANDOMIZE OFF CACHE BOOL "" FORCE)
set(SFIZZ_SHARED OFF CACHE BOOL "" FORCE)
set(ENABLE_LTO OFF CACHE BOOL "" FORCE)
set(JSON_BuildTests OFF CACHE INTERNAL "")

FetchContent_MakeAvailable(miniaudio sfizz json)

enable_language(C)
add_library(muse_miniaudio STATIC ${miniaudio_SOURCE_DIR}/miniaudio.c)
target_include_directories(muse_miniaudio SYSTEM PUBLIC ${miniaudio_SOURCE_DIR})
if(UNIX)
    find_package(Threads REQUIRED)
    target_link_libraries(muse_miniaudio PUBLIC Threads::Threads ${CMAKE_DL_LIBS} m)
endif()

if(MUSE_TESTS)
    # Test runner. MIT.
    FetchContent_Declare(doctest
        URL https://github.com/doctest/doctest/archive/2d0a9359a60c51affe2a9bebb1be1dca47868151.tar.gz # 2.5.3
        URL_HASH SHA256=e64542c4ea68e9f381ccf6eae924cfdd652567c87c142d76fe92644fb4608149
        SOURCE_SUBDIR do-not-use-its-cmake)
    FetchContent_MakeAvailable(doctest)
    add_library(muse_doctest INTERFACE)
    target_include_directories(muse_doctest SYSTEM INTERFACE ${doctest_SOURCE_DIR})
endif()
