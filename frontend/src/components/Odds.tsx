import {For, Show} from 'solid-js';
import {asOf, courseOf, deptName, nameOf} from '../catalog';
import {setDetail} from '../dialogs';
import {GROWTHS, growth, likely, odds, setGrowth, takeAdvice, type Subject, type Wish} from '../odds';
import {glaze, plan, rankOf} from '../plan';
import {Choose} from './Choose';

const never = (w: Wish) => w.why === 'clash' ? `與${nameOf(w.with!)}衝堂` : w.why === 'limit' ? '學校只收 20 個志願' : '';
/** The size of a course's part of the bar. Two courses of a subject can both be won, so the parts may add up to more than it. */
const part = (w: Wish, of: Subject) => w.chance / Math.max(of.chance, of.wishes.reduce((n, o) => n + o.chance, 0), .001) * of.chance;

/** A subject: the chance of any of its courses as one bar, and each course with its own part of it. */
function Chance(props: {of: Subject}) {
  const crowd = (w: Wish) => { const c = courseOf(w.code); if (never(w)) return never(w); return !c ? '' : c.cap0 === undefined ? '初選不限人數' : `${c.enrolled} 人登記，收 ${c.cap0} 人`; };
  return <li class={{weak: props.of.weak}}>
    <h4>{props.of.subject}<Show when={props.of.weak}><em>偏低</em></Show><strong class="num">{likely(props.of.chance)}</strong></h4>
    <div class="bar" aria-hidden="true"><For each={props.of.wishes} keyed={w => w.code}>{w => <i class="glaze hue" style={{...glaze(w().code), width: `${part(w(), props.of) * 100}%`}} />}</For></div>
    <ul><For each={props.of.wishes} keyed={w => w.code}>{w => <li>
      <i class="glaze hue num" style={glaze(w().code)} aria-label={`志願 ${w().rank}`}>{w().rank}</i>
      <button type="button" class="open" data-act="info" data-code={w().code} onClick={() => setDetail(w().code)}><span>{courseOf(w().code)?.name === props.of.subject ? '' : `${nameOf(w().code)}　`}{courseOf(w().code)?.teacher ?? '教師未定'}</span> <span class="num">{crowd(w())}</span></button>
      <span class="num">{never(w()) ? '抽不到' : likely(w().chance)}</span></li>}</For></ul>
  </li>;
}

export function Odds() {
  const advice = () => odds()?.suggestion, fresh = (code: string) => !plan().codes.includes(code);
  const offered = () => `${odds()?.dept ? `${deptName(odds()!.dept)}、` : ''}通識、語言和體育課裡`;
  const gains = () => (advice()?.subjects ?? []).flatMap((s, i) => {
    const was = odds()!.subjects[i], from = likely(was.chance), to = likely(s.chance);
    return from === to ? [] : [{subject: s.subject, from, to}];
  });
  const from = (code: string, i: number) => fresh(code) ? '新加入' : rankOf(code) === i + 1 ? '不變' : `原本志願 ${rankOf(code)}`;

  return <section id="odds" hidden={!odds()?.subjects.length}>
    <header><h3>中籤機會</h3>
      <Choose id="growth" label="登記人數" value={growth()} usual="30" quiet end width={180} choices={GROWTHS} onPick={setGrowth} /></header>
    <p>大字是抽中這一科任何一門的機會，下面是最後上到那一門的機會，所以備選通常不高。只能估計，因為沒有人知道別人把課排在第幾志願。</p>
    <ul class="chances"><For each={odds()?.subjects} keyed={s => s.subject + s.wishes[0]?.code}>{s => <Chance of={s()} />}</For></ul>
    <div id="advice"><Show when={advice()} fallback={<p>{odds()?.subjects.some(s => s.weak) ? `沒有找到更好的順序，${offered()}也沒有同科目的課可以補。` : '目前的順序已經很好，不用調整。'}</p>}>{a => <>
      <h4>建議的順序</h4>
      <Show when={gains().length}><ul class="gains"><For each={gains()} keyed={g => g.subject}>{g => <li>{g().subject}<span class="num">{g().from} → <b>{g().to}</b></span></li>}</For></ul></Show>
      <ol><For each={a().wishes}>{(code, i) => <li class={{fresh: fresh(code), same: rankOf(code) === i() + 1}}>
        <i class={['num', {glaze: !fresh(code), hue: !fresh(code)}]} style={fresh(code) ? {} : glaze(code)}>{i() + 1}</i>
        <button type="button" class="open" data-act="info" data-code={code} onClick={() => setDetail(code)}><span>{`${nameOf(code)}　${courseOf(code)?.teacher ?? '教師未定'}`}</span> <span class="num">{courseOf(code)?.when}</span></button>
        <span>{from(code, i())}</span></li>}</For></ol>
      <Show when={a().added.length}><p>{`新加入的課只從${offered()}挑。請先點開看備註，確認你的班級可以選。`}</p></Show>
      <button type="button" class="solid" data-act="advice" onClick={takeAdvice}>套用這個順序</button>
    </>}</Show></div>
    <p class="basis">{`依學校 2019 年說明的抽籤方式：先抽所有人的第 1 志願，再抽第 2 志願，依此類推。人數是 ${asOf()} 的資料。`}</p>
  </section>;
}
