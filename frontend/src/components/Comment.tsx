import {createEffect, Show} from 'solid-js';
import {nameOf} from '../catalog';
import {comment, commentOn, MOST} from '../comments';

/** The box for the user's comment on a course. */
export function CommentBox(props: {code: string}) {
  let box!: HTMLTextAreaElement;
  // Not bound with value=, so that nothing is written into the box while someone is still typing in it.
  createEffect(() => commentOn(props.code), text => { if (document.activeElement !== box) box.value = text; });
  const key = (e: KeyboardEvent) => {
    // Enter also ends the composing of a Chinese word.
    if (e.isComposing || e.key !== 'Enter' || e.shiftKey) return;
    e.preventDefault();
    box.blur();
  };
  return <textarea ref={box} class="comment" rows={1} maxlength={MOST} enterkeyhint="done" aria-label={`給${nameOf(props.code)}的留言`} placeholder="只有你看得到，例如：開學前問加簽"
    onInput={e => comment(props.code, e.currentTarget.value)} onKeyDown={key} />;
}

/** Says in a list that a course has a comment. The details have the box. */
export const Bubble = (props: {code: string}) => <Show when={commentOn(props.code)}>{text => <i class="bubble" role="img" title={text()} aria-label={`留言：${text()}`} />}</Show>;
