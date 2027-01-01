# Help for each word

What the editor shows when the mouse is over a word: what it means, and an example. `in play` means: only between the braces of `play`. `in make` means: where an instrument is described, `in synth` means: between the braces of `synth`, `in effects` the same for `effects`, and `in top` means: outside of all braces. A test checks that every example works and that no word is missing. Tables of all words are in [keywords](keywords.md).

## composition

A piece of music. Everything about it stands between { and }.

```musica
composition Nocturne {
    instrument Piano
    measure 1 { C4 E4 G4 C5 }
}
```

## part

Everything that one instrument or singer plays, in one place.

```musica
part vi {
    measure 1 { D5 half  A4 half }
    measure 2 { D5 whole }
}
```

## measure

One measure of music, also called a bar. The number is optional. Its notes must fill it exactly.

```musica
measure 1 { C4 D4 E4 F4 }
```

## repeat

Play again. Around measures it repeats them; inside a line it repeats notes.

```musica
repeat 2 {
    measure 1 { C4 D4 E4 F4 }
}
```

## repeat in play

Play this piece several times.

```musica
play Melody { repeat 2 }
```

## ending

A different ending for each time of a repeat.

```musica
repeat 2 {
    measure 1 { C4 D4 E4 F4 }
    ending 1 { measure 2 { G4 whole } }
    ending 2 { measure 3 { C4 whole } }
}
```

## section

A part of the piece with a name, such as a verse. With order you choose how they follow each other.

```musica
section Verse { measure 1 { C4 D4 E4 F4 } }
section Chorus { measure 2 { G4 whole } }
order Verse, Chorus, Verse
```

## order

The order in which the sections are played.

```musica
section Verse { measure 1 { C4 D4 E4 F4 } }
section Chorus { measure 2 { G4 whole } }
order Verse, Chorus, Verse
```

## pattern

Music to use again. The names in ( ) are inputs, which you choose each time you use it.

```musica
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

```musica
main {
    play Intro
    play Melody { after Intro }
}
```

## play

Plays a composition or a pattern in main. Between { and } you say how.

```musica
play Melody { after Intro  volume 80% }
```

## credits

Who made the piece, and where it comes from.

```musica
credits {
    composer "W. A. Mozart"
    license "CC0-1.0"
}
```

## instrument

Who plays, if there is only one player.

```musica
instrument Piano
measure 1 { C4 E4 G4 C5 }
```

## instrument in top

Makes an instrument of your own. After like comes the instrument that it starts from.

```musica
instrument LowGuitar like Guitar {
    strings D2 A2 D3 G3 B3 E4
}
```

## layer

One of several sounds that play together in one instrument.

```musica
instrument Dream {
    layer Piano { volume 100% }
    layer Violins { volume 40% }
}
```

## ensemble

A group of players with short names. A composition gets them with the word players.

```musica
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

```musica
use Violin as violin1

composition Song {
    measure 1 { violin1. D5 half  A4 half }
}
```

## note in top

One note with a name of its own. Use the name wherever a note can stand. The name starts with a small letter.

```musica
note home = D4

composition Song {
    instrument Piano
    measure 1 { home half  home + perfectFifth half }
}
```

## notes in top

Several notes with a name, with or without lengths. Then use only the name, or add each and a length. With for, only some instruments may play them.

```musica
notes theme = D4 F4 A4 D5

composition Song {
    instrument Piano
    measure 1 { theme each quarter }
    measure 2 { theme up octave }
}
```

## chord in top

Notes that sound together, with a name. Write chord before the name to play them.

```musica
chord bright = D4 F#4 A4

composition Song {
    instrument Piano
    measure 1 { chord bright whole }
}
```

## rhythm in top

Lengths and rests with a name. Write it after each: the notes get these lengths in order, and the rhythm starts again when there are more notes.

```musica
rhythm skipping = quarter. eighth quarter quarter

composition Song {
    instrument Piano
    measure 1 { C4 D4 E4 F4 each skipping }
}
```

## number in top

A number or a percentage with a name, for the tempo, a volume or a distance.

```musica
number fast = 140

composition Song {
    instrument Piano
    tempo fast
    measure 1 { C4 D4 E4 F4 }
}
```

## for in top

Only these instruments may use the value. Drums always need it.

```musica
notes beat for DrumKit = kick hihat snare hihat
use DrumKit as dr

composition Song {
    measure 1 { dr. beat each quarter }
}
```

## from in top

Takes single names from another file, so that they need no short name before them: use Arpeggio, tap from "patterns/basic".

```musica
// use Arpeggio, tap from "patterns/basic"
use Violin as vi
```

## as

Comes before a short name.

```musica
use Cello as cello1
```

## like

Names the instrument that yours starts from. You only write what is different.

```musica
instrument SoftPiano like Piano { volume 60% }
```

## players

Brings in everyone of an ensemble, with their short names.

```musica
players StringQuartet
measure 1 {
    violin1. D5 whole
    cello. D3 whole
}
```

## tempo

How fast the music is, in quarter notes per minute. You can also name another length.

```musica
tempo 90
measure 1 { C4 D4 E4 F4 }
```

## feel

How the music is played. Without it, Musica plays exactly what is written.

natural: like a careful person. The melody comes out, high notes are a little louder, and the players take a little time before a long note, a rest and the end.

swing: eighth notes go long, short, long, short, as in jazz.

```musica
feel natural
measure 1 { C4 E4 G4 half }
```

## tempo in play

With own before it: this piece keeps its own tempo.

```musica
play Melody { own tempo }
```

## meter

How many beats a measure has. In 3/4 it has three quarter notes.

```musica
meter 3/4
measure 1 { C4 E4 G4 }
```

## key

The key signature on the printed page. It never changes a note: F# is always written F#.

```musica
key D major
measure 1 { D4 F#4 A4 D5 }
```

## major minor

The kind of key, written after its note.

```musica
key E minor
measure 1 { E4 G4 B4 E5 }
```

## pickup

A short measure before the first full one.

```musica
pickup quarter
measure { G4 }
measure 1 { C5 whole }
```

## language

The language of the sung words.

```musica
language Latin
measure 1 { so. A4 "A-" half  G4 "men" half }
```

## by

Who composed the piece.

```musica
by "W. A. Mozart"
measure 1 { C4 whole }
```

## at

Sets something at a measure, from outside of it.

```musica
measure 1 { C4 whole }
measure 2 { C4 whole }
at measure 2 tempo 120
```

## sweep in effects

A name for an effect, if a player has two of a kind. Any name works. With it, or with the kind of the effect, a value can change during the piece.

```musica
use Violin as violin2 { effects { lowpass 300 Hz as sweep  lowpass 9 kHz } }
composition Sweep {
    at measure 1 to 2 violin2. sweep 300 Hz to 4000 Hz
    measure 1 { violin2. A4 whole }
    measure 2 { violin2. A4 whole }
}
```

## allow

Accepts a warning in the next measure. Write why.

```musica
allow P202 "two flutes play this"
measure 1 { fl. chord C5 E5 whole }
```

## to

A slow change from one tempo to another, or a last measure after at.

```musica
tempo 90 to 120
measure 1 { C4 D4 E4 F4 }
```

## to in make

Goes between the lowest and the highest note.

```musica
instrument MyFlute like Flute { range C4 to C7 }
```

## human

A singer: woman or man, and high, middle or low.

```musica
use human(woman, high) as singer1
```

## woman man high middle low

Choose the voice of a singer in human( ).

```musica
use human(man, low) as singer2
```

## label

The name on the printed page.

```musica
use Violin as violin1 { label "Violin I" }
```

## then

Goes on with the line above, for the same player.

```musica
vi. D5 half
then vi. A4 half
```

## also

Sounds together with the line above, for the same player. Good for the left hand on a piano.

```musica
pf. C5 half  G4 half
also pf. C3 whole
```

## sings

The words for the line above, one syllable for each note. A hyphen goes on with the word.

```musica
so. A4 half  G4 half
sings "A-men"
```

## verse

Words of another verse for the same notes.

```musica
so. A4 half  G4 half
sings "A-men"
sings verse 2 "Glo-ria"
```

## each

Gives one length to all notes before it.

```musica
C4 D4 E4 F4 G4 A4 B4 C5 each eighth
```

## rest

Silence. It needs a length, like a note.

```musica
C4 half  rest quarter  G4 quarter
```

## chord

Notes that sound together.

```musica
chord C4 E4 G4 half  chord F4 A4 C5 half
```

## same

The same as this player's measure before, or as another one.

```musica
measure 1 { C4 D4 E4 F4 }
measure 2 { same as measure 1 }
```

## pluck

For guitar: hold a chord, and play these strings one after the other. String 1 is the thinnest. Without strings, the whole chord sounds together. Musica finds the frets.

```musica
gt. pluck Em half strum  pluck D 4 3 2 1 each eighth
```

## with

The loudness of one note only.

```musica
C4 quarter  E4 quarter with f  G4 half
```

## ppp pp p

Soft. ppp is the softest. It stays until the next loudness word.

```musica
p C4 half  E4 half
```

## mp mf

Neither soft nor loud. Without any loudness word, music is mf.

```musica
mf C4 half  E4 half
```

## f ff fff

Loud. fff is the loudest. It stays until the next loudness word.

```musica
f C4 half  E4 half
```

## cresc

Slowly louder, until the next loudness word.

```musica
p cresc C4 D4 E4 F4 each quarter
```

## dim

Slowly softer, until the next loudness word.

```musica
f dim F4 E4 D4 C4 each quarter
```

## pedal

The pedal of a piano goes down with the next note, and the notes ring on. Written again, the old notes stop and the pedal goes down again: do this for a new harmony. pedal up lets it go. There is one pedal for all lines of the piano. Keys that are still held are never cut.

```musica
pedal C3 quarter  G3 quarter  pedal F3 quarter  pedal up  rest quarter
```

## tie

Joins this note to the next one, so they sound as one long note.

```musica
C5 half tie  C5 half
```

## tremolo

Repeats the note very fast. On strings it sounds like trembling.

```musica
vi. A4 whole tremolo
```

## trill

Changes quickly between the note and the one above it.

```musica
vi. A4 whole trill
```

## staccato

Short, with a little silence after it.

```musica
C5 D5 E5 F5 each quarter staccato
```

## accent

Stronger than the notes around it.

```musica
C5 quarter accent  D5 quarter  E5 half
```

## tenuto

Held for its full length.

```musica
C5 half tenuto  E5 half tenuto
```

## legato

Smooth, without a gap before the next note.

```musica
C5 D5 E5 F5 each quarter legato
```

## pizzicato

Plucked with a finger, on a violin and other bowed strings.

```musica
vi. D4 F#4 A4 D5 each quarter pizzicato
```

## bowed

Played with the bow again, after plucked notes.

```musica
vi. D4 half pizzicato  A4 half bowed
```

## muted

With a mute, which makes the sound softer and darker.

```musica
tpt. C5 whole muted
```

## hold

Waits on this note for longer than it is written.

```musica
C5 half  G4 half hold
```

## strum

The notes of a chord quickly one after the other, as on a guitar.

```musica
gt. chord E2 B2 E3 G3 whole strum
```

## whole w

As long as four quarter notes. The letter w means the same.

```musica
C4 whole
```

## half h

As long as two quarter notes. The letter h means the same.

```musica
C4 half  E4 half
```

## quarter q

One beat in 4/4. The letter q means the same.

```musica
C4 quarter  D4 quarter  E4 half
```

## eighth e

Half of a quarter note. The letter e means the same.

```musica
C4 D4 E4 F4 G4 A4 B4 C5 each eighth
```

## sixteenth s

A quarter of a quarter note. The letter s means the same.

```musica
C4 D4 E4 F4 each sixteenth  G4 half.
```

## thirtysecond t

An eighth of a quarter note. The letter t means the same.

```musica
C4 D4 E4 F4 G4 A4 B4 C5 each thirtysecond  G4 half.
```

## up down

Moves a whole pattern higher or lower.

```musica
Motif up perfectFifth  Motif down octave
```

## reversed

Plays a pattern backwards.

```musica
Motif reversed  G4 half
```

## mirrored

Turns a pattern upside down around a note.

```musica
Motif mirrored D4  G4 half
```

## stretched

Makes every note of a pattern longer.

```musica
Motif stretched 2
```

## minorSecond m2

A distance of 1 semitone, as from E to F.

```musica
Around(minorSecond)
```

## majorSecond M2

A distance of 2 semitones, as from C to D.

```musica
Around(majorSecond)
```

## minorThird m3

A distance of 3 semitones, as from D to F. It makes a chord sound minor.

```musica
Around(minorThird)
```

## majorThird M3

A distance of 4 semitones, as from C to E. It makes a chord sound major.

```musica
Around(majorThird)
```

## perfectFourth P4

A distance of 5 semitones, as from C to F.

```musica
Around(perfectFourth)
```

## perfectFifth P5

A distance of 7 semitones, as from C to G.

```musica
Around(perfectFifth)
```

## minorSixth m6

A distance of 8 semitones, as from E to C.

```musica
Around(minorSixth)
```

## majorSixth M6

A distance of 9 semitones, as from C to A.

```musica
Around(majorSixth)
```

## minorSeventh m7

A distance of 10 semitones, as from D to C.

```musica
Around(minorSeventh)
```

## majorSeventh M7

A distance of 11 semitones, as from C to B.

```musica
Around(majorSeventh)
```

## octave P8

A distance of 12 semitones: the next note with the same name.

```musica
Around(octave)
```

## octave in make

Moves a sound higher or lower by whole octaves.

```musica
instrument Bells like Glockenspiel { octave -1 }
```

## on

Chooses who plays.

```musica
play Motif on Piano
```

## start

When this piece begins: at a measure or after some seconds.

```musica
play Melody { start measure 3 }
```

## after

Begins when another piece ends.

```musica
play Melody { after Intro }
```

## pan

Where the sound comes from: left, right or center.

```musica
use Violin as violin1 { pan left 30% }
```

## left right center

Where the sound comes from. The number says how far.

```musica
use Violin as violin1 { pan right 40% }
```

## volume

How loud a player or a piece is, next to the others. In a composition it can change, for one player or for everyone. Loud and soft playing is written with p, f and cresc.

```musica
use Violin as vi { volume 80% }
composition Song {
    at measure 2 vi. volume 40% to 80%
    measure 1 { vi.D5 whole }
    measure 2 { vi.D5 whole }
}
```

## room

The room around the players: none, small, hall or church. For one player, a percentage says how much of the room is heard: 0% is very near, 200% is far away. A player can also have a room of their own.

```musica
use Flute as fl { room 200% }
use Soprano as so2 { room church 80% }
composition Song {
    room hall
    measure 1 { fl.D5 whole }
}
```

## bass treble

The tone, as with the knobs of an amplifier. bass is for low sounds and treble for high ones, and middle is between them.

```musica
use Cello as cello1 { bass down 30%  treble up 20% }
```

## middle in play

The tone between bass and treble, where most voices are.

```musica
play Melody { middle up 20% }
```

## even

Brings the loud and the soft notes of a player closer to each other, so that no note is lost.

```musica
use Guitar as guitar1 { even 40% }
```

## volume in make

How loud this instrument or layer is.

```musica
instrument SoftPiano like Piano { volume 60% }
```

## for

Repeats a piece until a time is full, but only complete times.

```musica
play Melody { for 30 seconds }
```

## cut

Stops exactly at the time, also in the middle of the music.

```musica
play Melody { for 30 seconds cut }
```

## seconds

A time that does not depend on the tempo.

```musica
play Melody { start 2.5 seconds }
```

## own

With tempo after it: this piece keeps its own tempo.

```musica
play Melody { own tempo }
```

## fade

Grows slowly out of silence, or back into it. It can stand in play, in main and in a composition.

```musica
play Melody { fade in 3 seconds }
```

## range

The lowest and the highest note.

```musica
instrument MyFlute like Flute { range C4 to C7 }
```

## clef

The sign at the start of the printed line: treble, bass, alto, tenor or percussion.

```musica
instrument LowFlute like Flute { clef bass }
```

## written

For instruments that are printed higher or lower than they sound.

```musica
instrument HornInF like Horn { written up P5 }
```

## kind

How one person plays it. Musica uses this for its warnings: fretted, keyboard, bowed, wind, drums or fixed.

```musica
instrument Lute {
    kind fretted
    strings E2 A2 D3 G3 B3 E4
    frets 12
}
```

## strings

The open strings, from the thickest to the thinnest.

```musica
instrument LowGuitar like Guitar { strings D2 A2 D3 G3 B3 E4 }
```

## frets

How many frets the neck has.

```musica
instrument ShortGuitar like Guitar { frets 12 }
```

## names

The names of the drums that this instrument has.

```musica
instrument SmallKit like DrumKit { names kick snare hihat }
```

## tone

The simple built-in sound: struck, plucked, bowed, blown, reed, brass, organ, voice or drums.

```musica
instrument Toy { tone plucked }
```

## midi

The number of the sound in other music programs, from 1 to 128. In an SF2 file it chooses the instrument.

```musica
instrument Toy { tone plucked  midi 25 }
```

## sound

A sound file of your own: SFZ, SF2 or SF3. It lies in the folder of the piece.

```musica
instrument MyPiano like Piano { sound "sounds/my-piano.sfz" }
```

## technique

A sound file for one way of playing.

```musica
instrument MyViolin like Violin { technique pizzicato "sounds/plucked.sfz" }
```

## loudness

When a layer plays: from one loudness to another.

```musica
instrument Growing {
    layer Flute { loudness ppp to mp }
    layer Trumpet { loudness mf to fff }
}
```

## composer

Who wrote the music.

```musica
credits { composer "Clara Schumann" }
```

## words

Who wrote the sung words.

```musica
credits { words "Emily Dickinson" }
```

## completed

Who finished the work of someone else.

```musica
credits { completed "F. X. Suessmayr" }
```

## arranger

Who changed the piece for other players.

```musica
credits { arranger "Your Name" }
```

## based

The edition or file that this was copied from.

```musica
credits {
    based on "An old edition" { publisher "Mutopia" }
}
```

## editor

Who prepared the printed edition.

```musica
credits { editor "Your Name" }
```

## typesetter

Who typed the printed edition.

```musica
credits { typesetter "Your Name" }
```

## publisher

Who published the edition.

```musica
credits { publisher "Mutopia" }
```

## source

Where the music was found.

```musica
credits { source "A book in the library" }
```

## address

Where it can be found on the internet.

```musica
credits { address "https://www.mutopiaproject.org" }
```

## license

What others may do with the piece.

```musica
credits { license "CC BY 4.0" }
```

## changes

What you changed.

```musica
credits { changes "Shorter ending" }
```

## remark

Anything else that people should know.

```musica
credits { remark "For my sister" }
```

## on in credits

Comes after based: the edition or file that this was copied from.

```musica
credits {
    based on "An old edition" { publisher "Mutopia" }
}
```

## up down in make

Printed higher or lower than it sounds. After it comes the distance.

```musica
instrument HornInF like Horn { written up P5 }
```

## struck plucked blown reed brass organ voice in make

One of the simple built-in sounds, for when there is no recording.

```musica
instrument Toy { tone plucked }
```

## bowed drums in make

A kind of instrument, and also one of the simple built-in sounds.

```musica
instrument MyViola like Viola { tone bowed }
```

## fretted keyboard wind fixed in make

How one person plays it. A wind instrument has one note at a time. Fixed means that it only has its own notes, like a harp.

```musica
instrument MyOboe like Oboe { kind wind }
```

## treble bass alto tenor percussion in make

The sign at the start of the printed line.

```musica
instrument LowFlute like Flute { clef bass }
```

## synth

A sound that you design yourself, from waves and filters. It needs at least one wave.

```musica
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

```musica
instrument Pad {
    synth {
        wave saw 100%
        wave square 40% octave -1
    }
}
```

## sine in synth

The softest and purest wave, like a whistle.

```musica
instrument Pad {
    synth {
        wave sine
    }
}
```

## triangle in synth

A soft wave, a little brighter than sine, like a simple flute.

```musica
instrument Pad {
    synth {
        wave triangle
    }
}
```

## saw in synth

A bright, full wave. With a lowpass it is good for strings, brass and bass.

```musica
instrument Pad {
    synth {
        wave saw
        lowpass 1500 Hz
    }
}
```

## square in synth

A hollow wave, like a clarinet or an old computer game.

```musica
instrument Pad {
    synth {
        wave square
    }
}
```

## noise in synth

A wave without a pitch, like wind or breath.

```musica
instrument Pad {
    synth {
        wave sine
        wave noise 10%
    }
}
```

## octave in synth

Moves this wave up or down by octaves.

```musica
instrument Pad {
    synth {
        wave saw
        wave sine 60% octave -1
    }
}
```

## detune in synth

Makes a wave wider: it sounds twice, a little lower on the left and a little higher on the right.

```musica
instrument Pad {
    synth {
        wave saw detune 8 cents
    }
}
```

## attack in synth

How long a note takes until it is loudest.

```musica
instrument Pad {
    synth {
        wave saw
        attack 400 ms
    }
}
```

## decay in synth

How long it takes from the loudest moment to the loudness of sustain.

```musica
instrument Pad {
    synth {
        wave saw
        decay 300 ms  sustain 40%
    }
}
```

## sustain in synth

How loud a held note stays. With 0% it dies away, like a plucked string.

```musica
instrument Pad {
    synth {
        wave saw
        decay 2 seconds  sustain 0%
    }
}
```

## release in synth

How long a note takes to die away after its end.

```musica
instrument Pad {
    synth {
        wave saw
        release 600 ms
    }
}
```

## lowpass in synth

Takes away what is above this frequency, so the sound gets darker.

```musica
instrument Pad {
    synth {
        wave saw
        lowpass 1200 Hz sharp 30%
    }
}
```

## highpass in synth

Takes away what is below this frequency, so the sound gets thinner.

```musica
instrument Pad {
    synth {
        wave saw
        highpass 200 Hz
    }
}
```

## sharp in synth

Makes the sound stronger just at the frequency of a filter. At 100% it almost whistles.

```musica
instrument Pad {
    synth {
        wave saw
        lowpass 800 Hz sharp 60%
    }
}
```

## vibrato in synth

Moves the pitch up and down: how many times in a second, and how far.

```musica
instrument Pad {
    synth {
        wave saw
        vibrato 5 Hz 20 cents
    }
}
```

## Hz in synth

Hertz: how many times something moves in a second. The note A4 is 440 Hz. For large numbers there is kHz.

```musica
instrument Pad {
    synth {
        wave saw
        lowpass 1200 Hz
    }
}
```

## ms in synth

Milliseconds. 1000 ms are one second.

```musica
instrument Pad {
    synth {
        wave saw
        attack 20 ms
    }
}
```

## cents in synth

A very small distance between pitches. 100 cents are one semitone.

```musica
instrument Pad {
    synth {
        wave saw detune 8 cents
    }
}
```

## effects

Changes how a player, a piece or everything sounds, in the order in which you write it. It can stand in `use`, in `play` and in `main`.

```musica
use Violin as violin1 {
    effects { highpass 80 Hz  delay eighth 35% }
}
```

## lowpass in effects

Takes away what is above this frequency, so the sound gets darker.

```musica
use Violin as violin1 {
    effects { lowpass 1200 Hz sharp 30% }
}
```

## highpass in effects

Takes away what is below this frequency, such as rumbling.

```musica
use Violin as violin1 {
    effects { highpass 80 Hz }
}
```

## boost in effects

Makes the sound louder around a frequency, or softer with a minus.

```musica
use Violin as violin1 {
    effects { boost 300 Hz -4 dB }
}
```

## compressor in effects

Turns down what is louder than this, so loud and soft come closer. 0 dB is the loudest a sound file can be.

```musica
use Violin as violin1 {
    effects { compressor -18 dB ratio 4 gain 3 dB }
}
```

## ratio in effects

How strongly a compressor works. With 4, what is 4 dB too loud becomes 1 dB too loud.

```musica
use Violin as violin1 {
    effects { compressor -18 dB ratio 4 }
}
```

## attack release in effects

How fast a compressor turns the sound down, and how fast it comes back.

```musica
use Violin as violin1 {
    effects { compressor -18 dB attack 10 ms release 120 ms }
}
```

## gain in effects

Makes the sound louder after a compressor.

```musica
use Violin as violin1 {
    effects { compressor -18 dB ratio 4 gain 6 dB }
}
```

## distortion in effects

The rough sound of an amplifier that is turned up too far.

```musica
use Violin as violin1 {
    effects { distortion 30% }
}
```

## chorus in effects

Makes one player sound like several who are never quite together.

```musica
use Violin as violin1 {
    effects { chorus 30% }
}
```

## delay in effects

Echoes: after which time, and how loud. A note length follows the tempo.

```musica
use Violin as violin1 {
    effects { delay eighth 35% feedback 40% }
}
```

## feedback in effects

How much of each echo comes back again. With 0% there is one echo.

```musica
use Violin as violin1 {
    effects { delay 250 ms 35% feedback 50% }
}
```

## sharp in effects

Makes the sound stronger just at the frequency of a filter.

```musica
use Violin as violin1 {
    effects { lowpass 800 Hz sharp 60% }
}
```

## Hz in effects

Hertz: how many times something moves in a second. The note A4 is 440 Hz. For large numbers there is kHz.

```musica
use Violin as violin1 {
    effects { lowpass 2 kHz  highpass 80 Hz }
}
```

## dB in effects

Decibels: 6 dB more is twice the size of the sound wave, and 10 dB more sounds about twice as loud.

```musica
use Violin as violin1 {
    effects { boost 2000 Hz 4 dB }
}
```

## ms in effects

Milliseconds. 1000 ms are one second.

```musica
use Violin as violin1 {
    effects { delay 250 ms 35% }
}
```

## plugin

Plays the notes with a CLAP plugin of this computer, in place of the sounds of Musica. The name and its settings stand in quotes. You allow a plugin once, with `musica plugins allow`. On a computer without it, the instrument keeps its usual sound.

```musica
instrument Lead like Piano {
    plugin "Surge XT" { "Filter 1 Cutoff" 40% }
}
```

## plugin in effects

Sends the sound through a CLAP plugin of this computer. You allow a plugin once, with `musica plugins allow`. On a computer without it, this effect is left out.

```musica
use Violin as violin1 {
    effects { plugin "My Reverb" { "Mix" 30% } }
}
```
