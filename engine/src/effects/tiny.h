// Sound that dies away becomes numbers so small that a processor needs many times longer for
// each of them. While a Tiny exists, they are 0 on its thread. Nobody can hear the difference.
#pragma once

#include <cstdint>

#if defined(__SSE__) || defined(_M_X64)
#include <xmmintrin.h>
#endif

namespace musica::effects {

class Tiny {
public:
    Tiny() : before_(get()) { set(before_ | kZero); }
    ~Tiny() { set(before_); }
    Tiny(const Tiny&) = delete;
    Tiny& operator=(const Tiny&) = delete;

private:
#if defined(__SSE__) || defined(_M_X64)
    using Word = unsigned;
    static constexpr Word kZero = 0x8040; // results and inputs
    static Word get() { return _mm_getcsr(); }
    static void set(Word word) { _mm_setcsr(word); }
#elif defined(__aarch64__)
    using Word = std::uint64_t;
    static constexpr Word kZero = Word(1) << 24;
    static Word get() {
        Word word = 0;
        __asm__ __volatile__("mrs %0, fpcr" : "=r"(word));
        return word;
    }
    static void set(Word word) { __asm__ __volatile__("msr fpcr, %0" : : "r"(word)); }
#else
    using Word = int;
    static constexpr Word kZero = 0;
    static Word get() { return 0; }
    static void set(Word) {}
#endif

    Word before_;
};

} // namespace musica::effects
