import type { ToolSpec } from './api';

export function toolCall(name: string, args: ToolSpec['arguments']): string {
  return JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }, null, 2);
}

export function toolParameters(input: ToolSpec['input_schema']) {
  return Object.entries(input.properties ?? {}).map(([name, property]) => ({
    name,
    required: input.required?.includes(name) ?? false,
    type: Array.isArray(property.type) ? property.type.join(' | ') : property.type,
    description: property.description,
  })).sort((a, b) => Number(b.required) - Number(a.required) || a.name.localeCompare(b.name));
}
