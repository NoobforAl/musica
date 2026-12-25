# Help for each word

What the editor shows when the mouse is over a word: what it means, and an example. `in play` means: only between the braces of `play`. `in make` means: where an instrument is described, `in synth` means: between the braces of `synth`, `in effects` the same for `effects`, and `in top` means: outside of all braces. A test checks that every example works and that no word is missing. Tables of all words are in [keywords](keywords.md).

## composition

A piece of music. Everything about it stands between { and }.

```muse
composition Nocturne {
    instrument Piano
    measure 1 { C4 E4 G4 C5 }
}
```

## part

Everything that one instrument or singer plays, in one place.

```muse
part vi {
    measure 1 { D5 half  A4 half }
    measure 2 { D5 whole }
}
```

## measure

One measure of music, also called a bar. The number is optional. Its notes must fill it exactly.

```muse
measure 1 { C4 D4 E4 F4 }
```

## repeat

Play again. Around measures it repeats them; inside a line it repeats notes.

```muse
repeat 2 {
    measure 1 { C4 D4 E4 F4 }
}
```

## repeat in play

Play this piece several times.

```muse
play Melody { repeat 2 }
```

## ending

A different ending for each time of a repeat.

```muse
repeat 2 {
    measure 1 { C4 D4 E4 F4 }
    ending 1 { measure 2 { G4 whole } }
    ending 2 { measure 3 { C4 whole } }
}
```

## section

A part of the piece with a name, such as a verse. With order you choose how they follow each other.

```muse
section Verse { measure 1 { C4 D4 E4 F4 } }
section Chorus { measure 2 { G4 whole } }
order Verse, Chorus, Verse
```

## order

The order in which the sections are played.

```muse
section Verse { measure 1 { C4 D4 E4 F4 } }
section Chorus { measure 2 { G4 whole } }
order Verse, Chorus, Verse
```

## pattern

Music to use again. The names in ( ) are inputs, which you choose each time you use it.

```muse
pattern Climb(root) {
    root quarter
    root + majorThird quarter
    root + perfectFifth half
}

composition Song {
    instrument Piano
    measure 1 { Climb(C4) }
    measure 2 { Climb(F4) }
}
```

## main

Plays several pieces together or one after the other.

```muse
main {
    play Intro
    play Melody { after Intro }
}
```

## play

Plays a composition or a pattern in main. Between { and } you say how.

```muse
play Melody { after Intro  volume 80% }
```

## credits

Who made the piece, and where it comes from.

```muse
credits {
    composer "W. A. Mozart"
    license "CC0-1.0"
}
```

## instrument

Who plays, if there is only one player.

```muse
instrument Piano
measure 1 { C4 E4 G4 C5 }
```

## instrument in top

Makes an instrument of your own. After like comes the instrument that it starts from.

```muse
instrument LowGuitar like Guitar {
    strings D2 A2 D3 G3 B3 E4
}
```

## layer

One of several sounds that play together in one instrument.

```muse
instrument Dream {
    layer Piano { volume 100% }
    layer Violins { volume 40% }
}
```

## ensemble

A group of players with short names. A composition gets them with the word players.

```muse
ensemble Duo {
    Violin as high
    Cello as low
}

composition Song {
    players Duo
    measure 1 {
        high. D5 whole
        low. D3 whole
    }
}
```

## use

Gives an instrument or a singer a short name, or brings in patterns and values from another file or a whole folder.

```muse
use Violin as violin1

composition Song {
    measure 1 { violin1. D5 half  A4 half }
}
```

## note in top

One note with a name of its own. Use the name wherever a note can stand. The name starts with a small letter.

```muse
note home = D4

composition Song {
    instrument Piano
    measure 1 { home half  home + perfectFifth half }
}
```

## notes in top

Several notes with a name, with or without lengths. Then use only the name, or add each and a length. With for, only some instruments may play them.

```muse
notes theme = D4 F4 A4 D5

composition Song {
    instrument Piano
    measure 1 { theme each quarter }
    measure 2 { theme up octave }
}
```

## chord in top

Notes that sound together, with a name. Write chord before the name to play them.

```muse
chord bright = D4 F#4 A4

composition Song {
    instrument Piano
    measure 1 { chord bright whole }
}
```

## rhythm in top

Lengths and rests with a name. Write it after each: the notes get these lengths in order, and the rhythm starts again when there are more notes.

```muse
rhythm skipping = quarter. eighth quarter quarter

composition Song {
    instrument Piano
    measure 1 { C4 D4 E4 F4 each skipping }
}
```

## number in top

A number or a percentage with a name, for the tempo, a volume or a distance.

```muse
number fast = 140

composition Song {
    instrument Piano
    tempo fast
    measure 1 { C4 D4 E4 F4 }
}
```

## for in top

Only these instruments may use the value. Drums always need it.

```muse
notes beat for DrumKit = kick hihat snare hihat
use DrumKit as dr

composition Song {
    measure 1 { dr. beat each quarter }
}
```

## from in top

Takes single names from another file, so that they need no short name before them: use Arpeggio, tap from "patterns/basic".

```muse
// use Arpeggio, tap from "patterns/basic"
use Violin as vi
```

## as

Comes before a short name.

```muse
use Cello as cello1
```

## like

Names the instrument that yours starts from. You only write what is different.

```muse
instrument SoftPiano like Piano { volume 60% }
```

## players

Brings in everyone of an ensemble, with their short names.

```muse
players StringQuartet
measure 1 {
    violin1. D5 whole
    cello. D3 whole
}
```

## tempo

How fast the music is, in quarter notes per minute. You can also name another length.

```muse
tempo 90
measure 1 { C4 D4 E4 F4 }
```

## feel

How the music is played. Without it, Muse plays exactly what is written.

natural: like a careful person. The melody comes out, high notes are a little louder, and the players take a little time before a long note, a rest and the end.

swing: eighth notes go long, short, long, short, as in jazz.

```muse
feel natural
measure 1 { C4 E4 G4 half }
```

## tempo in play

With own before it: this piece keeps its own tempo.

```muse
play Melody { own tempo }
```

## meter

How many beats a measure has. In 3/4 it has three quarter notes.

```muse
meter 3/4
measure 1 { C4 E4 G4 }
```

## key

The key signature on the printed page. It never changes a note: F# is always written F#.

```muse
key D major
measure 1 { D4 F#4 A4 D5 }
```

## major minor

The kind of key, written after its note.

```muse
key E minor
measure 1 { E4 G4 B4 E5 }
```

## pickup

A short measure before the first full one.

```muse
pickup quarter
measure { G4 }
measure 1 { C5 whole }
```

## language

The language of the sung words.

```muse
language Latin
measure 1 { so. A4 "A-" half  G4 "men" half }
```

## by

Who composed the piece.

```muse
by "W. A. Mozart"
measure 1 { C4 whole }
```

## at

Sets something at a measure, from outside of it.

```muse
measure 1 { C4 whole }
measure 2 { C4 whole }
at measure 2 tempo 120
```

## sweep in effects

A name for an effect, if a player has two of a kind. Any name works. With it, or with the kind of the effect, a value can change during the piece.

```muse
use Violin as violin2 { effects { lowpass 300 Hz as sweep  lowpass 9 kHz } }
composition Sweep {
    at measure 1 to 2 violin2. sweep 300 Hz to 4000 Hz
    measure 1 { violin2. A4 whole }
    measure 2 { violin2. A4 whole }
}
```

## allow

Accepts a warning in the next measure. Write why.

```muse
allow P202 "two flutes play this"
measure 1 { fl. chord C5 E5 whole }
```

## to

A slow change from one tempo to another, or a last measure after at.

```muse
tempo 90 to 120
measure 1 { C4 D4 E4 F4 }
```

## to in make

Goes between the lowest and the highest note.

```muse
instrument MyFlute like Flute { range C4 to C7 }
```

## human

A singer: woman or man, and high, middle or low.

```muse
use human(woman, high) as singer1
```

## woman man high middle low

Choose the voice of a singer in human( ).

```muse
use human(man, low) as singer2
```

## label

The name on the printed page.

```muse
use Violin as violin1 { label "Violin I" }
```

## then

Goes on with the line above, for the same player.

```muse
vi. D5 half
then vi. A4 half
```

## also

Sounds together with the line above, for the same player. Good for the left hand on a piano.

```muse
pf. C5 half  G4 half
also pf. C3 whole
```

## sings

The words for the line above, one syllable for each note. A hyphen goes on with the word.

```muse
so. A4 half  G4 half
sings "A-men"
```

## verse

Words of another verse for the same notes.

```muse
so. A4 half  G4 half
sings "A-men"
sings verse 2 "Glo-ria"
```

## each

Gives one length to all notes before it.

```muse
C4 D4 E4 F4 G4 A4 B4 C5 each eighth
```

## rest

Silence. It needs a length, like a note.

```muse
C4 half  rest quarter  G4 quarter
```

## chord

Notes that sound together.

```muse
chord C4 E4 G4 half  chord F4 A4 C5 half
```

## same

The same as this player's measure before, or as another one.

```muse
measure 1 { C4 D4 E4 F4 }
measure 2 { same as measure 1 }
```

## pluck

For guitar: hold a chord, and play these strings one after the other. String 1 is the thinnest. Without strings, the whole chord sounds together. Muse finds the frets.

```muse
gt. pluck Em half strum  pluck D 4 3 2 1 each eighth
```

## with

The loudness of one note only.

```muse
C4 quarter  E4 quarter with f  G4 half
```

## ppp pp p

Soft. ppp is the softest. It stays until the next loudness word.

```muse
p C4 half  E4 half
```

## mp mf

Neither soft nor loud. Without any loudness word, music is mf.

```muse
mf C4 half  E4 half
```

## f ff fff

Loud. fff is the loudest. It stays until the next loudness word.

```muse
f C4 half  E4 half
```

## cresc

Slowly louder, until the next loudness word.

```muse
p cresc C4 D4 E4 F4 each quarter
```

## dim

Slowly softer, until the next loudness word.

```muse
f dim F4 E4 D4 C4 each quarter
```

## tie

Joins this note to the next one, so they sound as one long note.

```muse
C5 half tie  C5 half
```

## tremolo

Repeats the note very fast. On strings it sounds like trembling.

```muse
vi. A4 whole tremolo
```

## trill

Changes quickly between the note and the one above it.

```muse
vi. A4 whole trill
```

## staccato

Short, with a little silence after it.

```muse
C5 D5 E5 F5 each quarter staccato
```

## accent

Stronger than the notes around it.

```muse
C5 quarter accent  D5 quarter  E5 half
```

## tenuto

Held for its full length.

```muse
C5 half tenuto  E5 half tenuto
```

## legato

Smooth, without a gap before the next note.

```muse
C5 D5 E5 F5 each quarter legato
```

## pizzicato

Plucked with a finger, on a violin and other bowed strings.

```muse
vi. D4 F#4 A4 D5 each quarter pizzicato
```

## bowed

Played with the bow again, after plucked notes.

```muse
vi. D4 half pizzicato  A4 half bowed
```

## muted

With a mute, which makes the sound softer and darker.

```muse
tpt. C5 whole muted
```

## hold

Waits on this note for longer than it is written.

```muse
C5 half  G4 half hold
```

## strum

The notes of a chord quickly one after the other, as on a guitar.

```muse
gt. chord E2 B2 E3 G3 whole strum
```

## whole w

As long as four quarter notes. The letter w means the same.

```muse
C4 whole
```

## half h

As long as two quarter notes. The letter h means the same.

```muse
C4 half  E4 half
```

## quarter q

One beat in 4/4. The letter q means the same.

```muse
C4 quarter  D4 quarter  E4 half
```

## eighth e

Half of a quarter note. The letter e means the same.

```muse
C4 D4 E4 F4 G4 A4 B4 C5 each eighth
```

## sixteenth s

A quarter of a quarter note. The letter s means the same.

```muse
C4 D4 E4 F4 each sixteenth  G4 half.
```

## thirtysecond t

An eighth of a quarter note. The letter t means the same.

```muse
C4 D4 E4 F4 G4 A4 B4 C5 each thirtysecond  G4 half.
```

## up down

Moves a whole pattern higher or lower.

```muse
Motif up perfectFifth  Motif down octave
```

## reversed

Plays a pattern backwards.

```muse
Motif reversed  G4 half
```

## mirrored

Turns a pattern upside down around a note.

```muse
Motif mirrored D4  G4 half
```

## stretched

Makes every note of a pattern longer.

```muse
Motif stretched 2
```

## minorSecond m2

A distance of 1 semitone, as from E to F.

```muse
Around(minorSecond)
```

## majorSecond M2

A distance of 2 semitones, as from C to D.

```muse
Around(majorSecond)
```

## minorThird m3

A distance of 3 semitones, as from D to F. It makes a chord sound minor.

```muse
Around(minorThird)
```

## majorThird M3

A distance of 4 semitones, as from C to E. It makes a chord sound major.

```muse
Around(majorThird)
```

## perfectFourth P4

A distance of 5 semitones, as from C to F.

```muse
Around(perfectFourth)
```

## perfectFifth P5

A distance of 7 semitones, as from C to G.

```muse
Around(perfectFifth)
```

## minorSixth m6

A distance of 8 semitones, as from E to C.

```muse
Around(minorSixth)
```

## majorSixth M6

A distance of 9 semitones, as from C to A.

```muse
Around(majorSixth)
```

## minorSeventh m7

A distance of 10 semitones, as from D to C.

```muse
Around(minorSeventh)
```

## majorSeventh M7

A distance of 11 semitones, as from C to B.

```muse
Around(majorSeventh)
```

## octave P8

A distance of 12 semitones: the next note with the same name.

```muse
Around(octave)
```

## octave in make

Moves a sound higher or lower by whole octaves.

```muse
instrument Bells like Glockenspiel { octave -1 }
```

## on

Chooses who plays.

```muse
play Motif on Piano
```

## start

When this piece begins: at a measure or after some seconds.

```muse
play Melody { start measure 3 }
```

## after

Begins when another piece ends.

```muse
play Melody { after Intro }
```

## pan

Where the sound comes from: left, right or center.

```muse
use Violin as violin1 { pan left 30% }
```

## left right center

Where the sound comes from. The number says how far.

```muse
use Violin as violin1 { pan right 40% }
```

## volume

How loud a player or a piece is, next to the others. In a composition it can change, for one player or for everyone. Loud and soft playing is written with p, f and cresc.

```muse
use Violin as vi { volume 80% }
composition Song {
    at measure 2 vi. volume 40% to 80%
    measure 1 { vi.D5 whole }
    measure 2 { vi.D5 whole }
}
```

## room

The room around the players: none, small, hall or church. For one player, a percentage says how much of the room is heard: 0% is very near, 200% is far away. A player can also have a room of their own.

```muse
use Flute as fl { room 200% }
use Soprano as so2 { room church 80% }
composition Song {
    room hall
    measure 1 { fl.D5 whole }
}
```

## bass treble

The tone, as with the knobs of an amplifier. bass is for low sounds and treble for high ones, and middle is between them.

```muse
use Cello as cello1 { bass down 30%  treble up 20% }
```

## middle in play

The tone between bass and treble, where most voices are.

```muse
play Melody { middle up 20% }
```

## even

Brings the loud and the soft notes of a player closer to each other, so that no note is lost.

```muse
use Guitar as guitar1 { even 40% }
```

## volume in make

How loud this instrument or layer is.

```muse
instrument SoftPiano like Piano { volume 60% }
```

## for

Repeats a piece until a time is full, but only complete times.

```muse
play Melody { for 30 seconds }
```

## cut

Stops exactly at the time, also in the middle of the music.

```muse
play Melody { for 30 seconds cut }
```

## seconds

A time that does not depend on the tempo.

```muse
play Melody { start 2.5 seconds }
```

## own

With tempo after it: this piece keeps its own tempo.

```muse
play Melody { own tempo }
```

## fade

Grows slowly out of silence, or back into it. It can stand in play, in main and in a composition.

```muse
play Melody { fade in 3 seconds }
```

## range

The lowest and the highest note.

```muse
instrument MyFlute like Flute { range C4 to C7 }
```

## clef

The sign at the start of the printed line: treble, bass, alto, tenor or percussion.

```muse
instrument LowFlute like Flute { clef bass }
```

## written

For instruments that are printed higher or lower than they sound.

```muse
instrument HornInF like Horn { written up P5 }
```

## kind

How one person plays it. Muse uses this for its warnings: fretted, keyboard, bowed, wind, drums or fixed.

```muse
instrument Lute {
    kind fretted
    strings E2 A2 D3 G3 B3 E4
    frets 12
}
```

## strings

The open strings, from the thickest to the thinnest.

```muse
instrument LowGuitar like Guitar { strings D2 A2 D3 G3 B3 E4 }
```

## frets

How many frets the neck has.

```muse
instrument ShortGuitar like Guitar { frets 12 }
```

## names

The names of the drums that this instrument has.

```muse
instrument SmallKit like DrumKit { names kick snare hihat }
```

## tone

The simple built-in sound: struck, plucked, bowed, blown, reed, brass, organ, voice or drums.

```muse
instrument Toy { tone plucked }
```

## midi

The number of the sound in other music programs, from 1 to 128. In an SF2 file it chooses the instrument.

```muse
instrument Toy { tone plucked  midi 25 }
```

## sound

A sound file of your own: SFZ, SF2 or SF3. It lies in the folder of the piece.

```muse
instrument MyPiano like Piano { sound "sounds/my-piano.sfz" }
```

## technique

A sound file for one way of playing.

```muse
instrument MyViolin like Violin { technique pizzicato "sounds/plucked.sfz" }
```

## loudness

When a layer plays: from one loudness to another.

```muse
instrument Growing {
    layer Flute { loudness ppp to mp }
    layer Trumpet { loudness mf to fff }
}
```

## composer

Who wrote the music.

```muse
credits { composer "Clara Schumann" }
```

## words

Who wrote the sung words.

```muse
credits { words "Emily Dickinson" }
```

## completed

Who finished the work of someone else.

```muse
credits { completed "F. X. Suessmayr" }
```

## arranger

Who changed the piece for other players.

```muse
credits { arranger "Your Name" }
```

## based

The edition or file that this was copied from.

```muse
credits {
    based on "An old edition" { publisher "Mutopia" }
}
```

## editor

Who prepared the printed edition.

```muse
credits { editor "Your Name" }
```

## typesetter

Who typed the printed edition.

```muse
credits { typesetter "Your Name" }
```

## publisher

Who published the edition.

```muse
credits { publisher "Mutopia" }
```

## source

Where the music was found.

```muse
credits { source "A book in the library" }
```

## address

Where it can be found on the internet.

```muse
credits { address "https://www.mutopiaproject.org" }
```

## license

What others may do with the piece.

```muse
credits { license "CC BY 4.0" }
```

## changes

What you changed.

```muse
credits { changes "Shorter ending" }
```

## remark

Anything else that people should know.

```muse
credits { remark "For my sister" }
```

## on in credits

Comes after based: the edition or file that this was copied from.

```muse
credits {
    based on "An old edition" { publisher "Mutopia" }
}
```

## up down in make

Printed higher or lower than it sounds. After it comes the distance.

```muse
instrument HornInF like Horn { written up P5 }
```

## struck plucked blown reed brass organ voice in make

One of the simple built-in sounds, for when there is no recording.

```muse
instrument Toy { tone plucked }
```

## bowed drums in make

A kind of instrument, and also one of the simple built-in sounds.

```muse
instrument MyViola like Viola { tone bowed }
```

## fretted keyboard wind fixed in make

How one person plays it. A wind instrument has one note at a time. Fixed means that it only has its own notes, like a harp.

```muse
instrument MyOboe like Oboe { kind wind }
```

## treble bass alto tenor percussion in make

The sign at the start of the printed line.

```muse
instrument LowFlute like Flute { clef bass }
```

## synth

A sound that you design yourself, from waves and filters. It needs at least one wave.

```muse
instrument Pad {
    synth {
        wave saw
        lowpass 1200 Hz
        attack 20 ms  release 600 ms
    }
}
```

## wave in synth

One wave of the sound: sine, triangle, saw, square or noise. The percentage says how strong it is next to the others.

```muse
instrument Pad {
    synth {
        wave saw 100%
        wave square 40% octave -1
    }
}
```

## sine in synth

The softest and purest wave, like a whistle.

```muse
instrument Pad {
    synth {
        wave sine
    }
}
```

## triangle in synth

A soft wave, a little brighter than sine, like a simple flute.

```muse
instrument Pad {
    synth {
        wave triangle
    }
}
```

## saw in synth

A bright, full wave. With a lowpass it is good for strings, brass and bass.

```muse
instrument Pad {
    synth {
        wave saw
        lowpass 1500 Hz
    }
}
```

## square in synth

A hollow wave, like a clarinet or an old computer game.

```muse
instrument Pad {
    synth {
        wave square
    }
}
```

## noise in synth

A wave without a pitch, like wind or breath.

```muse
instrument Pad {
    synth {
        wave sine
        wave noise 10%
    }
}
```

## octave in synth

Moves this wave up or down by octaves.

```muse
instrument Pad {
    synth {
        wave saw
        wave sine 60% octave -1
    }
}
```

## detune in synth

Makes a wave wider: it sounds twice, a little lower on the left and a little higher on the right.

```muse
instrument Pad {
    synth {
        wave saw detune 8 cents
    }
}
```

## attack in synth

How long a note takes until it is loudest.

```muse
instrument Pad {
    synth {
        wave saw
        attack 400 ms
    }
}
```

## decay in synth

How long it takes from the loudest moment to the loudness of sustain.

```muse
instrument Pad {
    synth {
        wave saw
        decay 300 ms  sustain 40%
    }
}
```

## sustain in synth

How loud a held note stays. With 0% it dies away, like a plucked string.

```muse
instrument Pad {
    synth {
        wave saw
        decay 2 seconds  sustain 0%
    }
}
```

## release in synth

How long a note takes to die away after its end.

```muse
instrument Pad {
    synth {
        wave saw
        release 600 ms
    }
}
```

## lowpass in synth

Takes away what is above this frequency, so the sound gets darker.

```muse
instrument Pad {
    synth {
        wave saw
        lowpass 1200 Hz sharp 30%
    }
}
```

## highpass in synth

Takes away what is below this frequency, so the sound gets thinner.

```muse
instrument Pad {
    synth {
        wave saw
        highpass 200 Hz
    }
}
```

## sharp in synth

Makes the sound stronger just at the frequency of a filter. At 100% it almost whistles.

```muse
instrument Pad {
    synth {
        wave saw
        lowpass 800 Hz sharp 60%
    }
}
```

## vibrato in synth

Moves the pitch up and down: how many times in a second, and how far.

```muse
instrument Pad {
    synth {
        wave saw
        vibrato 5 Hz 20 cents
    }
}
```

## Hz in synth

Hertz: how many times something moves in a second. The note A4 is 440 Hz. For large numbers there is kHz.

```muse
instrument Pad {
    synth {
        wave saw
        lowpass 1200 Hz
    }
}
```

## ms in synth

Milliseconds. 1000 ms are one second.

```muse
instrument Pad {
    synth {
        wave saw
        attack 20 ms
    }
}
```

## cents in synth

A very small distance between pitches. 100 cents are one semitone.

```muse
instrument Pad {
    synth {
        wave saw detune 8 cents
    }
}
```

## effects

Changes how a player, a piece or everything sounds, in the order in which you write it. It can stand in `use`, in `play` and in `main`.

```muse
use Violin as violin1 {
    effects { highpass 80 Hz  delay eighth 35% }
}
```

## lowpass in effects

Takes away what is above this frequency, so the sound gets darker.

```muse
use Violin as violin1 {
    effects { lowpass 1200 Hz sharp 30% }
}
```

## highpass in effects

Takes away what is below this frequency, such as rumbling.

```muse
use Violin as violin1 {
    effects { highpass 80 Hz }
}
```

## boost in effects

Makes the sound louder around a frequency, or softer with a minus.

```muse
use Violin as violin1 {
    effects { boost 300 Hz -4 dB }
}
```

## compressor in effects

Turns down what is louder than this, so loud and soft come closer. 0 dB is the loudest a sound file can be.

```muse
use Violin as violin1 {
    effects { compressor -18 dB ratio 4 gain 3 dB }
}
```

## ratio in effects

How strongly a compressor works. With 4, what is 4 dB too loud becomes 1 dB too loud.

```muse
use Violin as violin1 {
    effects { compressor -18 dB ratio 4 }
}
```

## attack release in effects

How fast a compressor turns the sound down, and how fast it comes back.

```muse
use Violin as violin1 {
    effects { compressor -18 dB attack 10 ms release 120 ms }
}
```

## gain in effects

Makes the sound louder after a compressor.

```muse
use Violin as violin1 {
    effects { compressor -18 dB ratio 4 gain 6 dB }
}
```

## distortion in effects

The rough sound of an amplifier that is turned up too far.

```muse
use Violin as violin1 {
    effects { distortion 30% }
}
```

## chorus in effects

Makes one player sound like several who are never quite together.

```muse
use Violin as violin1 {
    effects { chorus 30% }
}
```

## delay in effects

Echoes: after which time, and how loud. A note length follows the tempo.

```muse
use Violin as violin1 {
    effects { delay eighth 35% feedback 40% }
}
```

## feedback in effects

How much of each echo comes back again. With 0% there is one echo.

```muse
use Violin as violin1 {
    effects { delay 250 ms 35% feedback 50% }
}
```

## sharp in effects

Makes the sound stronger just at the frequency of a filter.

```muse
use Violin as violin1 {
    effects { lowpass 800 Hz sharp 60% }
}
```

## Hz in effects

Hertz: how many times something moves in a second. The note A4 is 440 Hz. For large numbers there is kHz.

```muse
use Violin as violin1 {
    effects { lowpass 2 kHz  highpass 80 Hz }
}
```

## dB in effects

Decibels: 6 dB more is twice the size of the sound wave, and 10 dB more sounds about twice as loud.

```muse
use Violin as violin1 {
    effects { boost 2000 Hz 4 dB }
}
```

## ms in effects

Milliseconds. 1000 ms are one second.

```muse
use Violin as violin1 {
    effects { delay 250 ms 35% }
}
```

## plugin

Plays the notes with a CLAP plugin of this computer, in place of the sounds of Muse. The name and its settings stand in quotes. You allow a plugin once, with `muse plugins allow`. On a computer without it, the instrument keeps its usual sound.

```muse
instrument Lead like Piano {
    plugin "Surge XT" { "Filter 1 Cutoff" 40% }
}
```

## plugin in effects

Sends the sound through a CLAP plugin of this computer. You allow a plugin once, with `muse plugins allow`. On a computer without it, this effect is left out.

```muse
use Violin as violin1 {
    effects { plugin "My Reverb" { "Mix" 30% } }
}
```
