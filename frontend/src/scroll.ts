import {createSignal} from 'solid-js';

/* The list is as long as all its courses, so that the scrollbar tells the truth and reaches any of them. Only the rows in or
   near the view exist. This needs rows of one height, which the style sheet sets. */

/** The lines of the list that exist, and how many courses stand side by side in one. */
export interface Span { from: number; to: number; across: number }
/** Lines beyond the view on each side, so that a turn of the wheel does not reach missing ones. */
const SPARE = 8;
/** Lines come and go a few at a time. */
const STEP = 4;
export const [span, setSpan] = createSignal<Span>({from: 0, to: 20, across: 1}, {equals: (a, b) => a.from === b.from && a.to === b.to && a.across === b.across});
/** How many courses are above the view. */
export const [passed, setPassed] = createSignal(0);
/** Whether the top is more than a view away. */
export const [far, setFar] = createSignal(false);

const panel = () => document.getElementById('find');
const list = () => document.getElementById('list');
let tall = 0, across = 1, head = 0;

/** Finds out which lines are in view. */
export function look() {
  const box = panel(), rows = list();
  if (!box || !rows || !tall || !box.clientHeight) return;
  const gone = (box.getBoundingClientRect().top - rows.getBoundingClientRect().top) / tall, high = box.clientHeight / tall;
  setSpan({from: Math.max(0, Math.floor((gone - SPARE) / STEP) * STEP), to: Math.max(STEP, Math.ceil((gone + high + SPARE) / STEP) * STEP), across});
  setPassed(Math.max(0, Math.floor(gone + head / tall + .1)) * across);
  setFar(box.scrollTop > box.clientHeight);
}
/** Reads the sizes that the style sheet gives for this window. */
export function measure() {
  const box = panel(), rows = list();
  if (!box || !rows || !box.clientHeight) return;
  const style = getComputedStyle(rows);
  tall = parseFloat(style.gridAutoRows) || tall;
  across = style.gridTemplateColumns.split(' ').length;
  head = parseFloat(getComputedStyle(box).scrollPaddingTop) || 0;
  look();
}
/** Back to the first course, before the list changes, so that no empty part of it is ever in view. */
export function toTop() {
  const box = panel();
  if (box) box.scrollTop = 0;
  look();
}

const calm = matchMedia('(prefers-reduced-motion:reduce)');
let goal = 0, until = 0;
/** Scrolls by a distance. Another press goes on from where the last one leads, not from where the panel is by then. */
export function glide(box: Element, by: number) {
  const now = performance.now(), most = box.scrollHeight - box.clientHeight;
  goal = Math.max(0, Math.min(most, (now < until ? goal : box.scrollTop) + by));
  until = now + 400;
  // A long way is a jump. Nobody can read what would fly past.
  box.scrollTo({top: goal, behavior: calm.matches || Math.abs(goal - box.scrollTop) > 3 * box.clientHeight ? 'instant' : 'smooth'});
}
/** The keys that scroll, for when the focus is in neither panel. Only these two mean nothing in a text field. */
const PAGES = ['PageDown', 'PageUp'];
export function scrollKey(e: KeyboardEvent): boolean {
  const at = e.target as Element;
  if (e.ctrlKey || e.altKey || e.metaKey || e.isComposing || at !== document.body && !(at.id === 'q' && PAGES.includes(e.key))) return false;
  const board = document.getElementById('board'), find = panel();
  const box = board && (!find?.clientHeight || board.matches(':hover')) ? board : find;
  if (!box) return false;
  // Some of the old view stays, to go on reading from.
  const page = Math.max(80, box.clientHeight - parseFloat(getComputedStyle(box).scrollPaddingTop || '0') - 90);
  const by = {PageDown: page, PageUp: -page, ' ': e.shiftKey ? -page : page, ArrowDown: 60, ArrowUp: -60, End: Infinity, Home: -Infinity}[e.key];
  if (!by) return false;
  e.preventDefault();
  glide(box, by);
  return true;
}
