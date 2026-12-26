import {nameOf} from '../catalog';
import {flipStar} from '../search';
import {starred} from '../stars';

/** Marks a course to be found again. */
export function Star(props: {code: string}) {
  const flip = (e: MouseEvent & {currentTarget: HTMLElement}) => {
    const row = e.currentTarget.closest('#list li'), next = row?.nextElementSibling ?? row?.previousElementSibling;
    flipStar(props.code);
    // The row may have left the list, and the keyboard should not have to start again from the top.
    if (row && !row.isConnected) next?.querySelector<HTMLElement>('.star')?.focus();
  };
  return <button type="button" class="star" data-act="star" title={starred(props.code) ? '取消收藏' : '收藏'} aria-pressed={starred(props.code) ? 'true' : 'false'} aria-label={`收藏${nameOf(props.code)}`} onClick={flip}>
    <svg class="icon" viewBox="0 0 18 18" aria-hidden="true"><path d="M9 1.9l2.2 4.5 4.9.7-3.55 3.45.85 4.9L9 13.1l-4.4 2.35.85-4.9L1.9 7.1l4.9-.7z" /></svg></button>;
}
