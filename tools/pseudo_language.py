#!/usr/bin/env python3
"""Pseudo language "Pseudo": creates from lang/de.json
a language file pseudo.json with lengthened texts, so that overflows in the
UI show up before a real translation.

Usage (only with a throwaway database, never with real data):

    python3 tools/pseudo_language.py <data folder>

<data folder> is the folder in which the database lies (where
-data points). The file goes to <data folder>/languages/pseudo.json; the program
reads it at the next start and offers "Pseudo" in the switch.
Never put it into lang/, never ship it.

Rules:
- Length by text length: up to 10 characters twice as long, 11 to 20 +80 %,
  21 to 50 +50 %, above that +30 %.
- The extra consists of words with spaces and accents (ẞṍṁȅ ẅőřđ),
  for every tenth key of one long single word.
- Border ⟦ at the start and ⟧ at the end; if it is missing in the display, the
  text has been cut off or does not come from the language file.
- Placeholders such as {name} stay unchanged.
- _meta.*, prefix.* and alias.* stay unchanged (recognising sheet and
  column names on import, not displayed).
"""

import json
import os
import sys

WORDS = ["ẞṍṁȅ", "ẅőřđ", "Ȧçćȅńţ", "ţȅẋţ", "ĺȍńğȅř", "ŕȕńđ", "ŵȉđȩ", "Ŝṗȑȁçĥȩ"]
LONG = "Ȧńẃȅńđűńğşšŷşţȅṁȁńṁȅłđűńğşťȁţűş"
KEEP = ("_meta.", "prefix.", "alias.")


def extra(n):
    """Extra length for a text with n characters."""
    if n <= 10:
        return n
    if n <= 20:
        return round(n * 0.8)
    if n <= 50:
        return round(n * 0.5)
    return round(n * 0.3)


def filler(length, long_word):
    if long_word:
        return (LONG * (length // len(LONG) + 1))[:max(length, 1)]
    out, i = [], 0
    while len(" ".join(out)) < length:
        out.append(WORDS[i % len(WORDS)])
        i += 1
    return " ".join(out)


def pseudo(value, index):
    if not value:
        return value
    add = extra(len(value))
    return "⟦" + value + " " + filler(add, index % 10 == 9) + "⟧"


def main():
    if len(sys.argv) != 2:
        print(__doc__.strip().split("\n\n")[1], file=sys.stderr)
        sys.exit(2)
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    # same folder as the program: languages/
    target = os.path.abspath(os.path.join(sys.argv[1], "languages"))
    if os.path.commonpath([target, os.path.join(root, "lang")]) == os.path.join(root, "lang"):
        sys.exit("Die Prüfsprache gehört nie nach lang/.")
    with open(os.path.join(root, "lang", "de.json"), encoding="utf-8") as f:
        de = json.load(f)
    out = {
        "_meta.name": "Pseudo",
        "_meta.locale": "de-DE",
        "_meta.date": de["_meta.date"],
        "_meta.complete": "true",
    }
    for i, (key, value) in enumerate(de.items()):
        if key.startswith("_meta."):
            continue
        out[key] = value if key.startswith(KEEP) else pseudo(value, i)
    os.makedirs(target, exist_ok=True)
    path = os.path.join(target, "pseudo.json")
    with open(path, "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False, indent=2)
        f.write("\n")
    print(f"{path}: {len(out) - 4} Texte")


if __name__ == "__main__":
    main()
