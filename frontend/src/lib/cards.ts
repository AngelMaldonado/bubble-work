// What the planner opens: a module (bubble) or a task (thread), with just
// enough to draw it in the calendar, the sequence and its sheet.
//
// It lived in Kanban.svelte; the kanban was removed and the card stayed,
// because the module sheet and the calendar still open it.
export type Card = {
  id: string;
  title: string;
  obj?: number;
  /** the objective's NAME; `obj` is only its position in the list */
  objName?: string;
  /** DERIVED from impact × urgency — never typed in by hand */
  prio?: string;
  due?: string;
  impact?: string;
  urgency?: string;
  notes?: string;
  /** how many threads it holds */
  pieces?: number;
  /** the NAME of the project it lives in */
  where?: string;
  /** when it was born, ISO */
  born?: string;
  /** the workspace id: what resolves its images */
  ws?: string;
  /** who is in charge: person ids (`bubbles.owners`) */
  owners?: string[];
};
