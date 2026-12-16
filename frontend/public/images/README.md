# Study artwork

## Role-specific set (2026-12-16)

Four original assets generated with the built-in imagegen tool, without reference images, people, readable text or logos. Optimized JPEG derivatives use native System.Drawing at quality 84, retaining each composition and aspect ratio; no semantic editing. Original PNGs remain in the author's generated-image library. No prior assets were overwritten.

| Asset | Scene / use | Original PNG | Width |
|---|---|---|---|
| counselor-desk-v1.jpg | Navy planner, folder/charts, pen and plant; counselor dashboard and login | exec-7a069bec-bca4-4710-99fe-9502639c8fe2.png | 1000 |
| student-study-v1.jpg | Sunny study corner, notebook, books and pencils; student welcome | exec-06620fce-0f70-4c70-b6af-31f0e2252ca2.png | 1000 |
| daily-report-v1.jpg | Paper-craft notebook, coral pencil, check tile; report intro and login | exec-9c0f82c2-480d-4033-9fb6-3d954bffa476.png | 720 |
| learning-progress-v1.jpg | Paper-craft steps, book and sprout; student statistics and empty states | exec-50753538-eefd-494d-acdb-93c3d8cd3ac9.png | 720 |

Shared art direction: editorial photography for the two workspaces; tactile paper/clay illustration for the smaller scenes; warm cream, slate/dusty blue, muted sage and coral, gentle daylight and no embedded UI. Images are decorative, have empty alt text and explicit dimensions, and load lazily. Encoding script: `.superpowers/sdd/2026-12-16-role-artwork/encode-assets.ps1`.

## Earlier set

Original project assets generated with the built-in imagegen tool on 2026-11-23. No reference-site assets were copied. WebP derivatives were resized/encoded with Pillow; the original generated PNGs remain in the user's generated-images library.

- `study-desk.webp`: natural morning-light editorial photograph, blank notebook, blue book, coral pencil and plant; no people, text or logos. 1000px wide, quality 82.
- `study-sketch.webp`: original charcoal marker/pencil sketchnote illustration of notebook, books, plant, pencil, curved arrow and checkmark, off-white background with sparse blue/coral accents; no text, diagram labels or mascot. 720px wide, quality 85.

Prompt set:

1. "Create an original editorial photograph for a Persian teen study-planner website. Natural soft morning window light, quiet inviting real desk with an open blank notebook, a blue cloth-covered book, a coral pencil, small green plant, pale warm wall. No people, no readable text, no logos, no screen, no diagram. Sophisticated authentic still life, tactile paper, airy soft blue and restrained coral accents, emotionally calm and encouraging without looking childish. Wide landscape crop, objects grouped with breathing room, a small scene that still reads on a mobile card. This is a photographic asset, not a UI mockup."
2. "Original hand-drawn illustration asset for a teen study planner website, on a clean off-white background. Style: informal black/charcoal fine marker and pencil outlines with slight natural irregularity, sparse hatching, like a carefully drawn whiteboard/sketchnote. A friendly open notebook, two stacked books, a pencil, a small potted plant and a gentle curved arrow connecting a tiny checkmark on a paper. Mostly charcoal linework, only small flat muted blue #2867AC and coral #F28C7A filled accents. Simple sophisticated readable composition, no faces, no cartoon mascot, no text or letters or numbers, no labels, no architecture diagram, no UI, no shadows, no border. Wide landscape composition, generous clear margins. Inspired by hand-drawn educational marker sketches; age appropriate for high-school students."
