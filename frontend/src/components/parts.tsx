import {createEffect, For, Show, type Element} from 'solid-js';
import type {Course} from '../catalog';
import {FRAMES, setFramed, syllabus} from '../dialogs';
import {clashes, joins, plan} from '../plan';

/** The syllabus on the school's page, in a frame where that is allowed. */
export function Syllabus(props: {course: Course; text: string; class?: string}) {
  return <Show when={FRAMES} fallback={
    <a class={['link', props.class]} href={syllabus(props.course)} target="_blank" rel="noopener" title="課號已填好，按「查詢」，再按「⋯」" aria-label={`在學校網站看${props.course.name}的課程大綱`}>{props.text}</a>
  }>
    <button type="button" class={['link', props.class]} data-act="site" data-code={props.course.code} aria-label={`${props.course.name}的課程大綱`} onClick={() => setFramed(props.course)}>{props.text}</button>
  </Show>;
}

/** What stands in the way of adding a course, if anything. */
export function conflict(c: Course): {class: 'spare' | 'warn'; text: string} | null {
  if (joins(c)) return {class: 'spare', text: `可當備選，加入後排為志願 ${plan().wish.length + 1}`};
  const names = [...new Set(clashes(c).map(o => o.name))];
  return names.length ? {class: 'warn', text: `與${names.join('、')}衝堂`} : null;
}

/** Several lines in one place. */
export function Lines(props: {of: string[]}) {
  return <For each={props.of}>{(line, i) => <><Show when={i()}><br /></Show>{line}</>}</For>;
}

export function Modal(props: {id: string; labelledby: string; code?: string; open: boolean; onClose: () => void; children: Element}) {
  let box!: HTMLDialogElement;
  createEffect(() => props.open, open => {
    if (open && !box.open) box.showModal();
    else if (!open && box.open) box.close();
  });
  return <dialog ref={box} id={props.id} aria-labelledby={props.labelledby} data-code={props.code} onClose={() => props.onClose()} onClick={e => { if (e.target === box) box.close(); }}>{props.children}</dialog>;
}
