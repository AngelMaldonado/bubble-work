---
name: welcome-animation
description: Design and build short, cinematic welcome screens for any app or site, on web or native. Use for a first-run welcome, a major-version reveal, an animated What's New, a welcome back after an absence, a milestone moment, a launch splash, or a scroll-driven intro story. Plans the emotional arc, layered composition, one signature reveal tied to something real, and a clear way into the product. Not for multi-step setup wizards, product tours with tooltips, or full marketing landing pages.
license: MIT (see LICENSE)
---

# Welcome Animation

Treat a welcome as a short scene with a single purpose. The viewer should remember **one thing** and know **where to go next**. The animation serves that one thing. It should not decorate the logo or the version number.

Adapted from Nate Herk's [Scroll Craft](https://github.com/nateherkai/scroll-craft/tree/75d81f74e83692add18cd7a8a8e078b8a887a579), under the [MIT license](LICENSE). This adaptation keeps the feeling curve, motion score, and layered staging. It does not require the upstream engine, external asset generation, or a landing-page build.

## 1. Brief the moment before choosing the motion

- Name the kind of welcome. It sets the job of each beat:

  | Kind | Viewer | Remember | Length |
  |---|---|---|---|
  | First run | New, knows nothing yet | The one outcome the product gives them | Short; land on the first real action |
  | Release / What's New | Returning, knows the product | The one change worth noticing | Short reveal; the rest in release notes |
  | Welcome back | Was away a while | What moved while they were gone | Short; land where they left off |
  | Milestone | Just did something meaningful | That it counted | Very short; never in the way of work |
  | Launch splash | Anyone, every launch | Brand, then content | Under ~1.5 s; never delays readiness |
  | Scroll story | Chose to explore | A sequence of ideas at their own pace | Self-paced; voluntary |

- Verify the facts the welcome shows against the real product: what has shipped, what is gated or opt-in, and what is still only planned. Show only what this viewer can actually use. Keep required information (migrations, terms, permissions) in readable text, not in animation frames.
- Settle four things: **who** sees it, **what** they should remember, **where** they land, and **how** they encounter it or replay it. Reuse answers already given. Ask only about decisions that change the story or the rollout. Label any creative choices you were asked to make, and any assumptions.
- Write one sentence from the viewer's side: “It's the app where ___” (first run) or “It's the update where ___” (release). Name an experience, not a technique. If the sentence would fit any product or any release, start again.
- If asked to prepare or storyboard, stop at the brief and the score. Do not wire the welcome into startup, and do not choose how it is persisted, on the owner's behalf.

## 2. Score the feeling, then the scene

Read [references/motion-score.md](references/motion-score.md) for the brief and score templates and an example treatment.

1. **Opening:** for returning people, start on something familiar so they know where they are. For new people, start on a promise: a concrete glimpse of the outcome, not a feature list.
2. **Signature moment:** stage one before/after contrast they could describe in words. Give this beat the strongest visual change, and enough stillness afterwards to read it. Build one bespoke motion around the real subject. A logo burst or a row of cards fading in is not a reveal.
3. **Close:** land on a complete, readable composition with one primary action. Point to notes or docs for the rest. The close holds until the person acts. It never fades to a blank screen.

Three beats are a starting point, not a quota. Give each beat a different motion job (for example hold, gather, settle) instead of repeating entrance effects. Write the emotional change before choosing each device. Use concrete details the person will recognize when they reach the real destination.

## 3. Build for an interruption, not a landing page

- Inspect the project first: any existing welcome or onboarding, brand marks, design tokens, icon and illustration sets, the i18n setup, and the motion utilities it already uses. Reuse its visual language. Keep a release or milestone welcome separate from first-run onboarding state; never reset or reuse that flag.
- Use the stack the project already has. On the web, prefer semantic markup with CSS transforms, opacity, and the Web Animations API. In native apps, use the platform's own animation system (SwiftUI, Compose, Flutter, React Native Reanimated). Add Lottie, Rive, WebGL, or a motion library only if the project already uses it or the signature moment truly needs it. Do not add a renderer, asset service, build step, or remote font for spectacle alone. No autoplay audio.
- Separate foreground, focal subject, and background when depth serves the story. Give each layer its own motion and overlap them on purpose, while keeping text legible. Animate composited properties. Avoid layout thrash and large unoptimized images, and make sure the first frame paints fast.
- Default to a brief, time-driven reveal with controls available immediately. Use **native scroll** only when asked for, or when the viewer needs a self-paced story. No scroll hijacking, long pinned sequences, or required pointer gestures. Scrolling in reverse must work and keep the reading order. On small screens, recompose the scene instead of shrinking the desktop stage.
- Show **Skip** and the way into the product from the first frame. In a modal, support Escape (or Back on Android), set sensible initial focus, and restore focus on close. Never gate work behind playback, setup, or a feature click. Put the copy in the project's translation catalogue; never bake text into images. Controls and key copy stay readable without motion, JS animation, or media. With reduced motion on (`prefers-reduced-motion` or the OS setting), show a deliberately composed still with the same information and destinations.
- If the rollout is in scope, agree on who is eligible, how dismissal works, and how to replay it. Prefer a per-person acknowledgement keyed to the welcome (for example its version). A preview or replay must not change eligibility. On dismissal, keep the route the person was headed to. Do not block on failed reads or missing assets. Showing the welcome must never change data, permissions, or feature flags.

## 4. Review the frames people will actually see

- Check it running, in a real browser or on a real device or simulator (use the project's browser or mobile tooling). Inspect the opening, the signature moment **and the frames in between**, and the final hold, on a wide layout and a narrow touch-sized one. Check light and dark themes, every shipped language, and reduced motion. For a scroll story, sample both directions and look for dead distance, clipping, and sudden jumps.
- Test keyboard and screen-reader basics, Skip from the first frame, the destination, and the still state. If it is wired into the app, also check: eligible people see it, ineligible people and people who already saw it don't, replay works, and an interrupted or failed load strands nobody. Use dev fixtures, never production accounts or real personal data.
- Watch it cold. What did you feel at each beat? What was the moment you remembered? Was the end obvious? If people would remember the effect but not the subject, revise the reveal. Report what you checked visually and what you didn't, with any preview URL or screenshots. A successful compile is not a visual check.
