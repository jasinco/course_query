import {createMemo, For, Show} from 'solid-js';
import {courseOf, nameOf} from '../catalog';
import {setDetail} from '../dialogs';
import {likely, odds} from '../odds';
import {glaze, inPlan, rankOf} from '../plan';
import {against, leftOut, offer, offered} from '../proposal';
import {dismiss, pullProposal} from '../server';

/** The ranking that AI agents propose. It lies beside the user's own, which only changes with the buttons. */
export function Offer() {
  /* The subjects whose chance would be another one. */
  const gains = createMemo(() => offered().flatMap(s => {
    const was = odds()?.subjects.find(o => o.subject === s.subject), from = was ? likely(was.chance) : '沒有排', to = likely(s.chance);
    return from === to ? [] : [{subject: s.subject, from, to}];
  }));
  const place = (code: string, i: number) => rankOf(code) === i + 1 ? '不變' : rankOf(code) ? `原本志願 ${rankOf(code)}` : '還沒排志願';
  const clash = (code: string) => { const c = courseOf(code), names = c ? [...new Set(against(c).map(o => o.name))] : []; return names.length ? `與${names.join('、')}衝堂` : ''; };

  return <section id="offer" hidden={!offer()}><Show when={offer()}>{p => <>
    <h3>AI 代理的建議</h3>
    <p>這是另外一份志願序，按下採用之前，你的不會改變。</p>
    <div class="slip">
      <Show when={p().note}><p class="say">{p().note}</p></Show>
      <Show when={gains().length}><ul class="gains"><For each={gains()} keyed={g => g.subject}>{g => <li>{g().subject}<span class="num">{g().from} → <b>{g().to}</b></span></li>}</For></ul></Show>
      <ol><For each={p().wishes}>{(code, i) => <li class={{fresh: !inPlan(code), same: rankOf(code) === i() + 1}}>
        <i class={['num', {glaze: rankOf(code) > 0, hue: rankOf(code) > 0}]} style={rankOf(code) ? glaze(code) : {}}>{i() + 1}</i>
        <button type="button" class="open" data-act="info" data-code={code} onClick={() => setDetail(code)}><span>{`${nameOf(code)}　${courseOf(code)?.teacher ?? '教師未定'}`}</span> <span class="num">{courseOf(code)?.when}</span>
          <Show when={clash(code)}><span class="warn">{clash(code)}</span></Show><Show when={p().reasons[code]}><span class="why">{p().reasons[code]}</span></Show></button>
        <Show when={!inPlan(code)} fallback={<span>{place(code, i())}</span>}>
          <button type="button" class="link" data-act="take" data-code={code} aria-label={`只加入 ${nameOf(code)}`} onClick={() => pullProposal(code)}>只加這門</button></Show></li>}</For></ol>
      <Show when={leftOut(p()).length}><p>{`建議裡沒有${leftOut(p()).join('、')}。採用後會留在最後面，不會移除。`}</p></Show>
      <div class="decide"><button type="button" class="solid" data-act="adopt" onClick={() => pullProposal()}>採用這份志願序</button><button type="button" class="link" data-act="dismiss" onClick={dismiss}>略過</button></div>
    </div></>}</Show></section>;
}
