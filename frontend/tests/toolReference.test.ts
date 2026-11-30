import { expect, test } from 'bun:test';
import { toolCall, toolParameters } from '../src/lib/toolReference';

test('tool examples show the MCP envelope and list required arguments first', () => {
  const args = { thread: 'moon-library#7', lines: 12 };
  expect(JSON.parse(toolCall('work_open', args))).toEqual({
    jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'work_open', arguments: args },
  });
  expect(toolParameters({
    properties: { lines: { type: 'integer' }, thread: { type: 'string', description: 'A thread reference' } },
    required: ['thread'],
  })).toEqual([
    { name: 'thread', required: true, type: 'string', description: 'A thread reference' },
    { name: 'lines', required: false, type: 'integer', description: undefined },
  ]);
  expect(toolParameters({})).toEqual([]);
});
