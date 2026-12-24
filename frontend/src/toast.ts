import {createSignal} from 'solid-js';

export interface Message { text: string; undo?: () => void }

export const [message, setMessage] = createSignal<Message | null>(null);
let timer: ReturnType<typeof setTimeout> | undefined;

/** Shows a short message for a few seconds, with an undo button if there is a way back. */
export function toast(text: string, undo?: () => void) {
  setMessage({text, undo});
  clearTimeout(timer);
  timer = setTimeout(() => setMessage(null), 6000);
}
