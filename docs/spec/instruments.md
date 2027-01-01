# Instruments

The instruments of Musica's official library. **Draft.** They are written in Musica, in the folder [library](../../library). `musica instruments` lists them.

- **Range** is sounding pitch, for an experienced player. The figures are common reference values from general knowledge, not measured. Players have not reviewed them yet, though Musica uses them for warnings.
- **Written** shows how the part is printed compared with how it sounds.
- **Sound** is a free source that contains the instrument, checked in December 2026. "None yet" means it works for notation and analysis, and plays with the test synth.
- **Phase** is when it arrives. `use` gives an instrument a short name.

**The first set (phase 3) has 17 instruments:** piano, violin, viola, cello, contrabass, harp, flute, oboe, clarinet, bassoon, horn, trumpet, trombone, tuba, timpani, guitar and bass guitar. That covers a small orchestra and most of a band.

## Strings: `musica/orchestra`

| Name | Range | Written | Kind | Sound | Phase |
|---|---|---|---|---|---|
| `Violin` | G3 to A7 | As sounding | `bowed` G3 D4 A4 E5 | VSCO 2 | 3 |
| `Violins` (a section) | G3 to A7 | As sounding | `bowed` G3 D4 A4 E5 | VSCO 2 (section) | 5 |
| `Viola` | C3 to E6 | As sounding | `bowed` C3 G3 D4 A4 | VSCO 2 (section) | 3 |
| `Cello` | C2 to C6 | As sounding | `bowed` C2 G2 D3 A3 | VSCO 2 (section) | 3 |
| `Contrabass` | E1 to G4 | Up P8 | `bowed` E1 A1 D2 G2 | VSCO 2 | 3 |
| `Harp` | C1 to G7 | As sounding | Range only | VSCO 2, VCSL | 3 |

## Woodwinds: `musica/orchestra`

| Name | Range | Written | Sound | Phase |
|---|---|---|---|---|
| `Piccolo` | D5 to C8 | Down P8 | VSCO 2 | 5 |
| `Flute` | C4 to C7 | As sounding | VSCO 2 | 3 |
| `Oboe` | Bb3 to G6 | As sounding | VSCO 2 | 3 |
| `EnglishHorn` | E3 to A5 | Up P5 | None yet | 5 |
| `Clarinet` (B♭) | D3 to Bb6 | Up M2 | VSCO 2 | 3 |
| `BassClarinet` (B♭) | Db2 to F5 | Up M9 | None yet | 5 |
| `Bassoon` | Bb1 to Eb5 | As sounding | VSCO 2 | 3 |
| `Contrabassoon` | Bb0 to Bb3 | Up P8 | None yet | 5 |
| `SopranoRecorder` | C5 to D7 | Down P8 | VCSL | 5 |
| `AltoRecorder` | F4 to G6 | As sounding | VCSL | 5 |

All use the `wind` kind.

## Brass: `musica/orchestra`

| Name | Range | Written | Sound | Phase |
|---|---|---|---|---|
| `Horn` (F) | B1 to F5 | Up P5 | VSCO 2 | 3 |
| `Trumpet` (B♭) | E3 to Bb5 | Up M2 | VSCO 2 | 3 |
| `Trombone` | E2 to Bb4 | As sounding | VSCO 2 | 3 |
| `BassTrombone` | Bb1 to Bb4 | As sounding | None yet | 5 |
| `Euphonium` | E2 to Bb4 | As sounding | None yet | 5 |
| `Tuba` | D1 to F4 | As sounding | VSCO 2 | 3 |

All use the `wind` kind.

## Saxophones: `musica/band`

| Name | Range | Written | Sound | Phase |
|---|---|---|---|---|
| `SopranoSax` (B♭) | Ab3 to Eb6 | Up M2 | MTG SoloSax | 5 |
| `AltoSax` (E♭) | Db3 to Ab5 | Up M6 | MTG SoloSax | 5 |
| `TenorSax` (B♭) | Ab2 to Eb5 | Up M9 | MTG SoloSax, VCSL | 5 |
| `BaritoneSax` (E♭) | Db2 to Ab4 | Up M13 | MTG SoloSax | 5 |

All use the `wind` kind.

## Guitars and other fretted instruments: `musica/band`

| Name | Range | Written | Strings, frets | Sound | Phase |
|---|---|---|---|---|---|
| `Guitar` (classical) | E2 to B5 | Up P8 | E2 A2 D3 G3 B3 E4, 19 | FreePats Spanish guitar | 3 |
| `ElectricGuitar` | E2 to D6 | Up P8 | E2 A2 D3 G3 B3 E4, 22 | FreePats FSBS, Karoryfer | 5 |
| `BassGuitar` | E1 to D#4 | Up P8 | E1 A1 D2 G2, 20 | FreePats YR, Karoryfer | 3 |
| `Ukulele` | C4 to A5 | As sounding | G4 C4 E4 A4, 12 | FreePats | 5 |
| `Mandolin` | G3 to A6 | As sounding | G3 D4 A4 E5, 17 | None yet: licence unclear | 5 |
| `Banjo` (5-string) | D3 to C6 | Up P8 | G4 D3 G3 B3 D4, 22 | Ganjo, up to A#4 | 5 |

All use the `fretted` mechanism. The mandolin has pairs of strings, modelled as four. The banjo's short G4 string starts at the fifth fret, so its top note comes from the D4 string. A steel-string acoustic guitar still needs a sound source.

## Keyboards: `musica/keys`

| Name | Range | Written | Sound | Phase |
|---|---|---|---|---|
| `Piano` | A0 to C8 | As sounding | Salamander, VCSL | 3 |
| `UprightPiano` | A0 to C8 | As sounding | VSCO 2, VCSL | 5 |
| `ElectricPiano` | E1 to E7 | As sounding | VCSL | 5 |
| `Harpsichord` | F1 to F6 | As sounding | VCSL | 5 |
| `Organ` | C2 to C7, pedals C2 to G4 | As sounding | VSCO 2, VCSL | 5 |
| `Celesta` | C4 to C8 | Down P8 | None yet | 5 |
| `Accordion` | F3 to A6 | As sounding | FreePats button accordion | 5 |

All use the `keyboard` mechanism.

## Tuned percussion: `musica/orchestra`

| Name | Range | Written | Sound | Phase |
|---|---|---|---|---|
| `Timpani` | D2 to C4 | As sounding | VSCO 2, VCSL | 3 |
| `Marimba` | C2 to C7 | As sounding | VSCO 2, VCSL | 5 |
| `Vibraphone` | F3 to F6 | As sounding | VCSL | 5 |
| `Xylophone` | F4 to C8 | Down P8 | VSCO 2, VCSL | 5 |
| `Glockenspiel` | G5 to C8 | Down two octaves | VSCO 2, VCSL | 5 |
| `TubularBells` | C4 to F5 | As sounding | VSCO 2, VCSL | 5 |
| `SteelDrum` | C4 to F6 | As sounding | jlearman SteelDrum | 5 |

These use `limbs`, with two or four mallets.

## Untuned percussion (phase 5)

| Name | Package | Contents | Sound |
|---|---|---|---|
| `DrumKit` | `musica/band` | See below | Virtuosity Drums |
| `OrchestralPercussion` | `musica/orchestra` | `snare` `bassdrum` `cymbals` `suspended` (a hanging cymbal) `gong` `triangle` `tambourine` `sleighbells` `whip` `woodblock` | VCSL |
| `LatinPercussion` | `musica/band` | `conga` `tumba` (a low conga) `bongohigh` `bongolow` `claves` `guiro` `cowbell` `cabasa` `shaker` `agogohigh` `agogolow` | VCSL |
| `HandDrums` | `musica/world` | `cajon` `cajonslap` `darbuka` `darbukarim` `framedrum` | VCSL |

Untuned instruments use the **names of the drums** in place of pitches. The instrument definition lists the names.

| Kit name | Drum | Kit name | Drum |
|---|---|---|---|
| `kick` | Bass drum | `hihat` | Closed hi-hat |
| `snare` | Snare | `openhat` | Open hi-hat |
| `tom1` `tom2` `tom3` | High to low toms | `ride` | Ride cymbal |
| `rim` | Rim click | `crash` | Crash cymbal |

## Voices: `musica/voices`

| Name | Range | Written | Phase |
|---|---|---|---|
| `Soprano` | C4 to C6 | As sounding | 5 |
| `MezzoSoprano` | A3 to A5 | As sounding | 5 |
| `Alto` | F3 to F5 | As sounding | 5 |
| `Tenor` | C3 to C5 | Up P8 | 5 |
| `Baritone` | G2 to G4 | As sounding | 5 |
| `Bass` | E2 to E4 | As sounding | 5 |

All use the `singer` kind. `human(woman, high)` is another way to write `Soprano`; see [singing](grammar.md#singing). The sound is a choir of real singers with five vowels (epic-choir). Sung text is part of the language from phase 2 and is printed from phase 7. Hearing real words is planned for [later](../open-checks.md#phase-10).

## World instruments: `musica/world`

| Group | Instruments | State |
|---|---|---|
| Sound available | Kalimba, mbira, balafon, đàn tranh, didgeridoo, darbuka, ocarina, harmonica, psaltery | VCSL; from phase 5 |
| Need tuning support first | Oud, tar, setar, santur, ney, sitar, erhu | No sound source verified |

Many of these use notes between the piano's keys. Musica cannot write those yet, and forcing them into twelve notes would be wrong. Microtonal pitch must be designed with musicians from each tradition before this group is added.

## Synthesizers: `musica/synth` (phase 5)

| Name | Use | Sound |
|---|---|---|
| `SynthLead` | Melody | Built-in synth |
| `SynthBass` | Bass | Built-in synth, FreePats |
| `SynthPad` | Sustained chords | Built-in synth, FreePats |
| `SynthPluck` | Short notes | Built-in synth |

They have no mechanism, so playability is not checked.

## Ensembles (phase 5)

| Name | Members |
|---|---|
| `StringQuartet` | 2 violins, viola, cello |
| `StringOrchestra` | 2 violin sections, violas, cellos, contrabasses |
| `WindQuintet` | Flute, oboe, clarinet, horn, bassoon |
| `BrassQuintet` | 2 trumpets, horn, trombone, tuba |
| `SaxQuartet` | Soprano, alto, tenor, baritone sax |
| `Choir` | Soprano, alto, tenor, bass |
| `RockBand` | Voice, 2 electric guitars, bass guitar, drum kit |
| `JazzCombo` | Trumpet, tenor sax, piano, contrabass, drum kit |
| `Orchestra` | Woodwinds, brass, percussion, harp, strings |

## Example: a small band

```musica
use TenorSax as sax
use ElectricGuitar as guitar
use BassGuitar as bass
use DrumKit as drums

composition Groove {
    tempo 104
    meter 4/4
    key G minor

    measure 1 {
        sax.G4 quarter.  A4 eighth  Bb4 half
        guitar.chord G3 Bb3 D4 quarter staccato  rest quarter
        then guitar.chord G3 Bb3 D4 quarter staccato  rest quarter
        bass.G1 D2 G2 D2
        drums.kick snare kick snare
    }
}
```

The sax part is written at sounding pitch. Musica transposes it for the player when printing.

## Guitar chord shapes

`pluck` knows major, `m`, `7`, `m7`, `maj7`, `dim` and `sus4` chords on every note, for each fretted instrument in any tuning. It looks for the shape that is easiest to hold: low on the neck, with few fingers and the root in the bass.

For a guitar in standard tuning, these shapes come first, because every guitarist knows them. Each number is a fret, `0` is an open string, and `–` is a string that is not played.

| Chord | 6 (E2) | 5 (A2) | 4 (D3) | 3 (G3) | 2 (B3) | 1 (E4) |
|---|---|---|---|---|---|---|
| `A` | – | 0 | 2 | 2 | 2 | 0 |
| `Am` | – | 0 | 2 | 2 | 1 | 0 |
| `A7` | – | 0 | 2 | 0 | 2 | 0 |
| `B7` | – | 2 | 1 | 2 | 0 | 2 |
| `Bm` | – | 2 | 4 | 4 | 3 | 2 |
| `C` | – | 3 | 2 | 0 | 1 | 0 |
| `C7` | – | 3 | 2 | 3 | 1 | 0 |
| `D` | – | – | 0 | 2 | 3 | 2 |
| `Dm` | – | – | 0 | 2 | 3 | 1 |
| `D7` | – | – | 0 | 2 | 1 | 2 |
| `E` | 0 | 2 | 2 | 1 | 0 | 0 |
| `Em` | 0 | 2 | 2 | 0 | 0 | 0 |
| `E7` | 0 | 2 | 0 | 1 | 0 | 0 |
| `F` | 1 | 3 | 3 | 2 | 1 | 1 |
| `G` | 3 | 2 | 0 | 0 | 0 | 3 |
| `G7` | 3 | 2 | 0 | 0 | 0 | 1 |

Each string rings until it is plucked again or the chord changes. The printed lengths stay as written.

## Sound sources

| Source | Licence |
|---|---|
| [VSCO 2 CE](https://github.com/sgossner/VSCO-2-CE), [VCSL](https://github.com/sgossner/VCSL) | CC0 |
| [FreePats Spanish guitar](https://github.com/freepats/spanish-classical-guitar), [electric guitar](https://github.com/freepats/electric-guitar-FSBS-clean), [electric bass](https://github.com/freepats/electric-bass-YR), [ukulele](https://github.com/freepats/ukulele1), [accordion](https://github.com/freepats/button-accordion-HN) | CC0 |
| [Karoryfer guitars](https://github.com/sfzinstruments/karoryfer.black-and-green-guitars), [Karoryfer basses](https://github.com/sfzinstruments/karoryfer.black-and-blue-basses), [Virtuosity Drums](https://github.com/sfzinstruments/virtuosity_drums) | CC0 |
| [jlearman SteelDrum](https://github.com/sfzinstruments/jlearman.SteelDrum) | Unlicense |
| [Salamander Grand Piano](https://github.com/sfzinstruments/SalamanderGrandPiano) V3 by Alexander Holm, with values from the SFZ file by kinwie. Changed for Musica | [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/): credit required |
| [epic-choir](https://github.com/thepok/epic-choir), made from [VocalSet](https://doi.org/10.5281/zenodo.1442513) | CC BY 4.0: credit required |
| [MTG SoloSax](https://github.com/sfzinstruments/MTG.SoloSax) | CC BY 4.0: credit required |

Licences are those stated by each repository. The recordings have not been listened to yet, and their real sampled ranges may be narrower than the tables above.
