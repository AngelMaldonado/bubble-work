## Show it when a diagram helps

Use the smallest diagram that makes the decision clearer, next to the text it explains. Mermaid renders in messages and question bodies: `sequenceDiagram` for interactions, `flowchart LR` for dependencies, `stateDiagram-v2` for states, `erDiagram` for data, `gantt` or `timeline` for dates, and `mindmap` for a branching decision tree.

Use a `mermaid` code fence with the diagram type first. Keep ids short and plain, labels quoted where supported, and diagrams around 15 nodes or fewer. Avoid `;`, `#`, nested quotes and custom styles in labels. The app sets the theme.

<sub>Adapted from `show-me` in humanlayer/skills (MIT License, Dex Horthy).</sub>
