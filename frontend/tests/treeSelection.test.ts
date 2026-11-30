import { afterEach, beforeEach, expect, test } from 'bun:test';
import { readTreeSelection, saveTreeSelection } from '../src/lib/treeSelection';
import { parse, wikiUrl } from '../src/lib/routes';
// The descriptor, not the value: restoring `{value: original}` left a
// read-only `localStorage` (or an `undefined` one that did not exist) for the
// next test file.
const original = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
beforeEach(() => {
 const values = new Map<string,string>();
 Object.defineProperty(globalThis,'localStorage',{configurable:true,value:{getItem:(k:string)=>values.get(k)??null,setItem:(k:string,v:string)=>values.set(k,v)}});
});
afterEach(() => {
 if (original) Object.defineProperty(globalThis,'localStorage',original);
 else delete (globalThis as Record<string, unknown>).localStorage;
});
test('without memory, picks the first file, not a folder',()=>{
 expect(readTreeSelection('u','thread.a',['doc','page:notes.md'])).toBe('doc');
 expect(readTreeSelection('u','empty',[])).toBe('');
});
test('remembers available ids and isolates user and tree',()=>{
 saveTreeSelection('u','thread.a','page:notes.md');
 expect(readTreeSelection('u','thread.a',['doc','page:notes.md'])).toBe('page:notes.md');
 expect(readTreeSelection('other','thread.a',['doc','page:notes.md'])).toBe('doc');
 expect(readTreeSelection('u','thread.b',['doc','page:notes.md'])).toBe('doc');
});
test('a deleted or forbidden selection falls back to the first file',()=>{
 saveTreeSelection('u','prompts','agents/planner');
 expect(readTreeSelection('u','prompts',['agents/operators','guide'])).toBe('agents/operators');
});
test('blocked storage does not break navigation',()=>{
 Object.defineProperty(globalThis,'localStorage',{configurable:true,get(){throw new Error('blocked');}});
 expect(()=>saveTreeSelection('u','wiki','README.md')).not.toThrow();
 expect(readTreeSelection('u','wiki',['README.md'])).toBe('README.md');
});
test('a wiki link without a file may resolve from memory; an explicit link keeps its target',()=>{
 expect(parse(wikiUrl('alpha'))).toEqual({kind:'wiki',slug:'alpha',page:''});
 expect(parse(wikiUrl('alpha','docs/una decisión.md'))).toEqual({kind:'wiki',slug:'alpha',page:'docs/una decisión.md'});
});
