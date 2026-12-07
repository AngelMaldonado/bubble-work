# Notification images

`notify-*.png` (512 px): one per kind of notification, chosen per kind in BubbleBar's Settings → Notifications.
Generated with `gpt-image-2.6` through an OpenAI-compatible images API (`/v1/images/edits`, 1024 px, transparent),
with `bubble-render.png` and `frontend/public/i3d/{question,fire,calendar}-tint.png` as references, then trimmed and
fitted to 86% of a 512 px canvas. The sounds are `sounds.py`.

Style, before each prompt:

> A single app illustration in the exact finish of the attached reference icons: a soft, inflated, rounded 3D render (like a balloon or a soft clay toy), smooth matte surface with gentle highlights, slight three-quarter view, centred, no text or letters, no ground shadow, no background scene, transparent background. The object's natural, cheerful colours. It includes the orange brand bubble orb from the first reference (the glossy warm orange-to-red bubble sphere with a soft white sheen, exactly as in that reference; never blue or green) so it reads as part of the same app.

- `notify-bubble`: The brand bubble orb with two small fresh bubbles rising from it and a tiny four-point sparkle: a new bubble was born.
- `notify-thread`: The brand bubble orb with a soft coral thread spool beside it and a loose strand of thread curling around the orb: a new thread.
- `notify-report`: A soft cream paper sheet with a few rounded lines and a small yellow pencil, the brand orb resting on its top corner like a seal: your daily report waits.
- `notify-grill-from`: A soft warm-orange speech bubble with a big rounded question mark on it, a small friendly flame at its base, and a small round faceless person bust behind it, the brand orb small at the side: someone is asking you.
- `notify-grill`: The brand bubble orb with a soft violet speech bubble holding a rounded question mark floating at its top-right and a small friendly flame below: a grill waits for your answers.
- `notify-cycle-ending`: The brand bubble orb beside a soft rounded hourglass in deep charcoal and warm amber, the last of its sand falling, a soft dark vignette ring hugging the hourglass: a cycle is about to end.
- `notify-cycle-cut`: The brand bubble orb resting on a soft pale ice-blue snowflake cushion, with a soft rounded pair of scissors in cool silver beside it and two small casino chips (one orange, one slate) stacked in front: the cycle was cut and the cooldown begins.
- `notify-update`: The brand bubble orb inside a soft rounded circular refresh arrow in mint green, with a tiny four-point sparkle: an update is ready.
