# Branding

Lyrebird's current mark is a placeholder — a Fraunces-style "L" lettermark
on the app's accent color. A proper logo is wanted. This page is the design
brief and prompt sheet for anyone who wants to take it on.

## The idea

The name **lyrebird** carries two ideas:

1. **The bird** — the superb lyrebird, an Australian songbird that mimics
   anything it hears. Its display posture is iconic: tail feathers fanning
   forward into a full lyre shape over its head.
2. **The lyre** — the ancient stringed instrument its feathers resemble,
   and the literal root of its name.

The mark we want fuses both: **a bird whose body or tail is a lyre**.
The bird is singing; the lyre is the song. Warm, hand-drawn, honest —
the same feeling as the listening room UI.

### Reference composition

- A single bird, side profile, small and calm — closed-eye smile, pointed
  beak, thin legs
- Its curved back forms the bottom bowl of a lyre
- Two tall, gently curved lyre arms rise from the back
- Five thin, slightly uneven strings connect the arms
- Optional: a hint of tail feathers at the bottom

Alternate:

- A small bird perched atop a tall lyre
- Its long tail feathers fan out behind and **become** the strings

Both read at 16×16 if kept simple. Anything more detailed will not.

## Design constraints

- **Readable at 16×16 pixels.** This is the primary size — the browser tab
  favicon. If it doesn't read at 16px, it's not the mark.
  - Rough rule: three elements maximum (lyre frame, bird head + beak,
    string lines)
  - No fine hairlines, no interior shading, no cross-hatching
  - No text
- **Palette** — either black on white (favicon template), or accent
  `#2d6f66` on canvas `#f3f2ec` (matches the app chrome).
- **Style** — hand-drawn, warm, slightly imperfect. Not corporate,
  not neon, not "tech startup". Think field guide, not SaaS.
- **Consistent with the type** — Fraunces is the display font. Its optical
  variety gives character; the mark should feel like it belongs in the
  same family.

## Prompts

Feed any of these to Gemini (or your image model of choice). For best
results, include a reference image alongside the prompt — Gemini works
better with an example to lean on.

### Hero logo (matches the reference)

~~~text
Minimalist hand-drawn logo mark, black ink on pure white background.
A single subject: a bird (lyrebird) whose body doubles as a lyre.
The bird's curved back forms the bottom of the lyre; two tall gently
curved lyre arms rise from the back; five thin, slightly uneven vertical
strings connect them; the bird's head and pointed beak extend from the
right side with a small closed-eye smile; two thin legs and a small
hint of tail at the bottom. Brush-pen line style, organic uneven stroke
weight, hand-drawn warmth — but simplified, clean, traceable as vector.
Centered, one single mark, generous white margin all around.
Pure black lines with a few solid black fills, no shading, no gray,
no gradients, no color, no text, no frame, no background.
Flat, high contrast, iconic, readable at small sizes.
~~~

### Ultra-simplified (favicon)

~~~text
Ultra-simplified single-color icon for a favicon: the silhouette of a
bird merged with a lyre. A bold U-shaped lyre frame with five short
vertical strings; a bird's small round head with a curved beak pokes
out on the right; two tiny legs at the bottom. Solid black silhouette
on pure white, no outline, no interior detail — one bold shape only.
Must be instantly readable at 16×16 pixels. Centered, one subject,
no text, no shading, no gradient, no background elements.
~~~

### Alternate — perched bird

~~~text
Minimalist ink logo: a small bird perched on top of a tall lyre,
its long tail feathers fanning out behind and becoming the strings of
the instrument. Simple brush-pen strokes, slightly uneven line weight.
Black on pure white, high contrast, hand-drawn but clean and traceable.
Centered single mark with generous white space, no text, no gradient,
no shading, no background.
~~~

### Geometric variant

~~~text
Flat geometric mark: a lyre shape made of clean strokes, with a small
stylized bird head and beak on the right side of the frame — one
continuous silhouette. Even line weight, rounded corners, minimal
detail. Solid black on white. Modern logo mark, not hand-drawn,
must read clearly at 16px. Centered, no text, no shading, no gradient.
~~~

## Tracing workflow

1. Generate with Gemini (or your tool) — pick the cleanest output.
   Aim for 1024px+ before tracing; more pixels → better contours.
2. Open in **Affinity Designer** → *Vectorize* → "High detail".
   Adjust threshold around 50% for a black/white split — this gives
   filled shapes rather than single-line strokes (which is what a logo
   wants).
3. Simplify aggressively:
   - Drop the strings if they vanish at 16×16
   - Thicken the outline
   - Keep only 3 elements: lyre U-frame, bird head + beak, tail hint
4. Export:
   - `lyrebird-logo.svg` — main mark, any size
   - `favicon.svg` — 32×32 viewBox, ultra-simplified version
   - `apple-touch-icon.png` — 180×180, main logo with canvas background
5. Drop the SVGs into `web/src/lib/assets/` (replacing `favicon.svg`),
   the PNG into `web/static/`.
6. Open a PR with:
   - the exports
   - a preview at 16×16 and at full size

## Currently shipped

Placeholder — "L" lettermark in the accent color `#2d6f66` on canvas
`#f3f2ec`, in a rounded square:

- File: [`web/src/lib/assets/favicon.svg`](../web/src/lib/assets/favicon.svg)
- Used as the browser favicon via `<link rel="icon">` in `+layout.svelte`

Replaced as soon as a proper mark lands.