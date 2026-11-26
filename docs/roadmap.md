# Roadmap

What is being built next, in order. Nothing here is shipped until it moves to
the other docs.

## Reports, next

- **Report notifications.** BubbleBar tells its person a Report waits, and
  answers it in a small native form; app activity sampled on macOS as one
  more source.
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
