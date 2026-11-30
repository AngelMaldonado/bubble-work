Make app icons with your image generation tool. They must match the attached reference icons in style exactly: a soft, inflated, rounded 3D render (like a balloon or a soft clay toy), smooth matte surface with gentle highlights, centred, slight three-quarter view, a single object, no text unless a numeral or letter is asked for, no ground shadow, no background scene, transparent background, square canvas.

Every icon comes in three variants, shown by the references in ./refs:
- "clay": everything in matte white-grey clay (calendar-clay.png).
- "color": everything in the brand gradient, aqua-green to blue (calendar-color.png).
- "tint": the object's natural colours (calendar-tint.png, numbers-tint.png, bubble-tint.png).

Generate the clay one of each icon first and keep its exact shape for the other two variants, so the three read as one object in three finishes. Icons asked for as a family (numbers, a series) share one shape language, thickness and proportions.

For each icon: if the generator gives an opaque background, remove it so the background is truly transparent. Then, with Python and PIL, trim the empty margins, fit the object into a 128x128 RGBA canvas so it fills about 86% of it by its longer side, centred, and save it as `./icons/<name>-<variant>.png`. Do not create or change any other file. At the end, list the files you wrote.

The icons to make:
