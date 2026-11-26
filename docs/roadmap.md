# Roadmap

What is being built next, in order. Nothing here is shipped until it moves to
the other docs.

## Reports without step-by-step reporting

- **The checkout collect.** At a person's end-of-day time, `bw collect` reads
  git in the linked repositories, the AI session transcripts and the local
  thread copies, and a headless AI drafts their **Report**: what moved, per
  thread, with questions where it is unsure. The person confirms it; what they
  confirm is published to their threads. Until it ships, lean tokens report
  nothing during a session.
- **The ESP collector.** A device each person claims, which beeps when a Report
  waits for answers (MQTT, embedded broker).

## Structure

- Split `internal/bubble` by domain and the MCP tools by group.
- Port live checks to Go tests as areas are touched.
- One migration baseline at v2.0.

## Inputs, Shape Up style

- **Voice and 💡.** WhatsApp voice notes transcribed; a 💡 reaction captures a
  message from any chat.
- **The Dumper.** An AI that labels each Dump item, groups repeats into
  signals and the Dump into themes (embeddings), shown as a map.
- **Grill Me "pitch" mode.** Grills a shaper through the five ingredients.
