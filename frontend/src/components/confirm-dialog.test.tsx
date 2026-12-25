import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { ConfirmProvider, useConfirm, type ConfirmAnswer } from './confirm-dialog';

function Asker({ onAnswer }: { onAnswer: (answer: ConfirmAnswer) => void }) {
  const confirm = useConfirm();
  const ask = async () =>
    onAnswer(await confirm({ title: 'Xoá?', text: 'Không lấy lại được.', confirmLabel: 'Xoá', danger: true, also: { label: 'Giữ mô hình', checked: true } }));
  return <button onClick={ask}>Hỏi</button>;
}

function open() {
  const onAnswer = vi.fn();
  render(<ConfirmProvider><Asker onAnswer={onAnswer} /></ConfirmProvider>);
  const opener = screen.getByText('Hỏi');
  opener.focus();
  fireEvent.click(opener);
  return { onAnswer, opener };
}
const button = (name: string) => screen.getByRole('button', { name });

test('focus starts on cancel, stays inside, and returns after Escape', async () => {
  const { onAnswer, opener } = open();
  expect(screen.getByRole('alertdialog', { name: 'Xoá?' })).toBeTruthy();
  expect(document.activeElement).toBe(button('Huỷ'));

  button('Xoá').focus();
  fireEvent.keyDown(document.activeElement ?? document, { key: 'Tab' });
  expect(document.activeElement).toBe(button('Đóng'));
  fireEvent.keyDown(document.activeElement ?? document, { key: 'Tab', shiftKey: true });
  expect(document.activeElement).toBe(button('Xoá'));

  fireEvent.keyDown(document.activeElement ?? document, { key: 'Escape' });
  await waitFor(() => expect(onAnswer).toHaveBeenCalledWith(null));
  expect(screen.queryByRole('alertdialog')).toBeNull();
  expect(document.activeElement).toBe(opener);
});

test('the answer carries the extra box, which is a focusable drawn control', async () => {
  const { onAnswer } = open();
  const box = screen.getByRole('checkbox', { name: 'Giữ mô hình' });
  expect(box.tagName).toBe('BUTTON');
  expect(box.tabIndex).toBe(0);
  expect(box.getAttribute('aria-checked')).toBe('true');
  fireEvent.click(box);
  expect(box.getAttribute('aria-checked')).toBe('false');
  fireEvent.click(button('Xoá'));
  await waitFor(() => expect(onAnswer).toHaveBeenCalledWith({ also: false }));
});
