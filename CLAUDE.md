# CLAUDE.md

## Language

Write everything that goes into the repository in English: commit messages, code
comments, the README and other documentation.

## Ask, don't assume

When something is unclear, ask the user before going further. Do not decide it
yourself and carry on.

## Keep amtui simple

Do not add explanations to the interface that it does not need. For example, a
button that closes amtui needs no line under it saying that pressing the button
closes amtui.

## Global, not tied to one country

amtui is for listeners anywhere. Do not build behavior, defaults, labels or
documentation around one country or language. Names in any script (Latin,
Cyrillic, Greek, Arabic, Hangul, Chinese, Japanese and others) must be sorted,
shown and searched equally well. Handling added for one language must either
work for the others or be written so that they can be added.

## Linux only

Do not add code or documentation for macOS or Windows.

## License

Do not remove the original author's copyright notice from `LICENSE`.
