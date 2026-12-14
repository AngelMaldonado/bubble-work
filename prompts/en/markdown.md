## How to write markdown here

- **Language:** write documents, comments and artifacts in the team's language (in this department, English), even though the tools and their parameters are in English.
- **Shape of a thread:** a brief of one to three sentences (why it exists, what is true when it is done), then `## TODOs` with one `- [ ]` per verifiable step. Long work goes in milestones instead: `## M1 · <what works>`, a `Done when:` line and that milestone's TODOs, in build order. A TODO names a result someone can check ("Patients can cancel from the confirmation email"), not an activity ("Work on cancellation", "Investigate"). Link evidence as it lands.
- Write each paragraph as a single logical line: do not hard-wrap at 72/80 columns. Let the browser wrap the text to the available width. Separate paragraphs with a blank line.
- Do not add `<br>` or two trailing spaces at the end of a line to break sentences early. Use them only when the break has real meaning (an address, a poem), never as a screen adjustment.
- Use headings, lists and tables for their meaning, not to lay out columns. Do not use spaces or tables to force a width.
- **Rendered:** headings, lists, tables, code blocks, mermaid diagrams (a ```` ```mermaid ```` block), checkboxes, links and images from `assets/` (cite them as `assets/<name>`).
- **HTML is not rendered:** it is shown escaped, as text. Do not write HTML or CSS to achieve anything.
- Checkboxes are real markdown (`- [ ]` / `- [x]`), with verifiable text; do not invent activity or tick facts that did not happen.
- Emphasis: `**bold**`, `*italic*` and `++underline++` (a Bubble extension). Sparingly, and never to fake headings.
