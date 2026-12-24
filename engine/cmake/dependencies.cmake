# Third-party libraries for the audio engine, pinned to exact versions.
# Licences and reasons: docs/dependencies.md
include(FetchContent)

# Speakers, reading and writing audio files. MIT-0 or public domain.
FetchContent_Declare(miniaudio
    URL https://github.com/mackron/miniaudio/archive/877ea4a7c2601c7b0f2a44e83dfac42e6470fea6.tar.gz # 0.11.26
    URL_HASH SHA256=b142cefa199ec27cfe77c5da7514d4a82fdc208444dd0abef947efeada14b60d
    SOURCE_SUBDIR do-not-use-its-cmake)

# Plays SFZ instruments. BSD-2-Clause. No release since 1.2.3 (January 2024),
# so this is a commit from 2026-12-23. It downloads Abseil, SIMDe and pugixml.
FetchContent_Declare(sfizz
    URL https://github.com/sfztools/sfizz/archive/d55c5384341e2b92f0f56e00f3d346438b7647c3.tar.gz
    URL_HASH SHA256=36ebcec012572182ae9e25c32a804ee35794b3cd3e807ca2f70c7bab358d7a06
    EXCLUDE_FROM_ALL)

# Reads the music sent by the Go program. MIT.
FetchContent_Declare(json
    URL https://github.com/nlohmann/json/archive/55f93686c01528224f448c19128836e7df245f72.tar.gz # 3.12.0
    URL_HASH SHA256=67f4cdd9ca930c9c1e130af4a437c7fc98fab77a2846fc2d2a14b4943831f8ef
    EXCLUDE_FROM_ALL)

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
