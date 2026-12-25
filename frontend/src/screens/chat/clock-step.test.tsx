import { expect, test } from 'vitest';
import { Step, StepState } from '../../api/localai/internal/agent';
import { stepAbout, stepTitle } from './step-text';

test('a look at the clock tells the time that was seen', () => {
  const step = new Step({ n: 1, tool: 'get_time', state: StepState.Done, detail: new Date(new Date().getFullYear(), 11, 25, 20, 15).toISOString() });
  expect([stepTitle(step), stepAbout(step)]).toEqual(['Đã xem giờ', '25/12, 20:15']);
  expect(stepAbout(new Step({ ...step, state: StepState.Running, detail: '' }))).toBe('');
});
