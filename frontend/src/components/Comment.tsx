import {createEffect, createSignal, flush, onSettled, Show} from 'solid-js';
import {nameOf} from '../catalog';
import {comment, commentOn, MOST} from '../comments';

/** The box for the user's comment on a course. With onDone it is there only while they write, and has the cursor. */
export function CommentBox(props: {code: string; onDone?: () => void}) {
  let box!: HTMLTextAreaElement;
  // Not bound with value=, so that nothing is written into the box while someone is still typing in it.
  createEffect(() => commentOn(props.code), text => { if (document.activeElement !== box) box.value = text; });
  onSettled(() => {
    if (!props.onDone) return;
    box.focus();
    box.setSelectionRange(box.value.length, box.value.length);
  });
  const key = (e: KeyboardEvent) => {
    // Enter also ends the composing of a Chinese word.
    if (e.isComposing || !(e.key === 'Enter' && !e.shiftKey || e.key === 'Escape' && props.onDone)) return;
    e.preventDefault();
    const row = box.closest('li');
    box.blur();
    // A browser in the background does not report the blur.
    props.onDone?.();
    flush();
    row?.querySelector<HTMLElement>('[data-act=comment]')?.focus();
  };
  return <textarea ref={box} class="comment" rows={1} maxlength={MOST} enterkeyhint="done" aria-label={`給${nameOf(props.code)}的留言`} placeholder="只有你看得到，例如：開學前問加簽"
    onInput={e => comment(props.code, e.currentTarget.value)} onKeyDown={key} onBlur={() => props.onDone?.()} />;
}

/** The comment in a row of a list, and the word that starts one. Both open the box. */
export function commenting(code: () => string) {
  const [writing, setWriting] = createSignal(false), write = () => setWriting(true);
  return {
    Text: () => <Show when={writing()} fallback={<Show when={commentOn(code())}>{text =>
      <button type="button" class="comment" data-act="comment" aria-label={`修改留言：${text()}`} onClick={write}><Bubble /><span>{text()}</span></button>}</Show>}>
      <CommentBox code={code()} onDone={() => setWriting(false)} /></Show>,
    Start: (props: {class?: string; hidden?: boolean}) => <button type="button" class={['link', props.class]} hidden={props.hidden} data-act="comment" aria-label={`給${nameOf(code())}留言`} onClick={write}>留言</button>,
  };
}

const Bubble = () => <svg class="icon" viewBox="0 0 18 18" aria-hidden="true"><path d="M3 3.5h12v8.5H8.5L5 15v-3H3z" /></svg>;
