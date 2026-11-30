import { expect, test } from 'bun:test';
import { shiftCalendarDate } from '../src/lib/calendarDate';
const parts=(d:Date)=>[d.getFullYear(),d.getMonth()+1,d.getDate()];
test('January 31 moves to February without skipping the month',()=>{
 expect(parts(shiftCalendarDate(new Date(2026,0,31),1))).toEqual([2026,2,28]);
});
test('a year jump keeps the day as far as it exists',()=>{
 expect(parts(shiftCalendarDate(new Date(2024,1,29),12))).toEqual([2025,2,28]);
});
test('going back crosses years and does not mutate the source date',()=>{
 const at=new Date(2026,0,31);
 expect(parts(shiftCalendarDate(at,-1))).toEqual([2025,12,31]);
 expect(parts(at)).toEqual([2026,1,31]);
});
