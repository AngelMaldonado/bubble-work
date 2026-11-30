import { expect, test } from 'bun:test';
import { toggleMarkdownTodo } from '../src/lib/markdownTodo';
test('toggles only the requested checkbox, even when two texts are equal', () => {
 expect(toggleMarkdownTodo('- [ ] igual\n- [ ] igual\n',1,true)).toBe('- [ ] igual\n- [x] igual\n');
});
test('respects the server\'s source index after a code sample', () => {
 const md='```md\n- [ ] ejemplo\n```\n\n- [ ] real\n';
 expect(toggleMarkdownTodo(md,1,true)).toBe(md.replace('- [ ] real','- [x] real'));
});
test('keeps indentation, asterisk, accents and CRLF when unticking', () => {
 expect(toggleMarkdownTodo('  * [X] acción\r\n',0,false)).toBe('  * [ ] acción\r\n');
});
test('does not invent a todo on an invalid index', () => {
 expect(() => toggleMarkdownTodo('- frase\n',0,true)).toThrow();
});
