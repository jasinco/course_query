import {createMemo, For, Show, type Element} from 'solid-js';
import {LIVE, courseOf, fmt, nameOf, type Course} from '../catalog';
import {openImport, setDetail} from '../dialogs';
import {sayAll} from '../periods';
import {copy, copyWishes, glaze, outcome, plan, planned, rankClashing, rankOf, shared, toggle, toggleWish, unranked, wipe} from '../plan';
import {toTop} from '../scroll';
import {filters, free, hits, setFree} from '../search';
import {savePlan} from '../server';
import {setView} from '../storage';
import {Bubble} from './Comment';
import {Grid} from './Grid';
import {Odds} from './Odds';
import {Offer} from './Offer';
import {Wishes} from './Wishes';

/** One course in the lists below the timetable. */
export function Line(props: {code: string; class?: Record<string, boolean>; shift?: string; before?: Element; extra?: Element}) {
  const backup = (c: Course) => {
    const over = outcome().backup.get(c.code);
    return !over ? '' : rankOf(over.code) ? `　志願 ${rankOf(over.code)} 的備選` : `　已有${over.name}`;
  };
  return <li class={props.class} style={{transform: props.shift}}>{props.before}
    <Show when={courseOf(props.code)} fallback={<span>{`${props.code} 不在這份課程資料中`}<Bubble code={props.code} /></span>}>{c =>
      <button type="button" class="open" data-act="info" data-code={props.code} onClick={() => setDetail(props.code)}><b>{c().name}<Bubble code={props.code} /></b><span class="num"><span class="code">{props.code}</span>{`　${c().when}　${c().credit} 學分${backup(c())}`}</span></button>}</Show>
    <div class="acts">{props.extra}<button type="button" class="link" data-act="toggle" data-code={props.code} aria-label={`移除 ${nameOf(props.code)}`} onClick={() => toggle(props.code)}>移除</button></div>
  </li>;
}

export function Board() {
  const some = () => planned().length > 0;
  const credits = () => outcome().taken.reduce((n, c) => n + c.credit, 0);
  const count = () => `${outcome().taken.length} 門${outcome().backup.size ? `，備選 ${outcome().backup.size} 門` : ''}`;
  const Hint = () => <p id="hint">按課程旁的＋加入課表，或用「匯入選課清單」帶入學校選課系統的課表。點選或拖曳空格，就只列出那些時段的課；按星期或節次可一次選整排。怕沒抽中，就把備選的課也加進來，再排志願序。</p>;
  const pairs = createMemo(() => planned().flatMap((a, i, all) => all.slice(i + 1).flatMap(b => {
    const slots = rankOf(a.code) && rankOf(b.code) ? [] : shared(a, b), tell = (c: Course) => a.name === b.name ? `${c.name} ${c.code}` : c.name;
    return slots.length ? [`${tell(a)} 與 ${tell(b)}（${sayAll(slots)}）`] : [];
  })));
  const settled = createMemo(() => plan().codes.filter(code => !rankOf(code)));
  const must = createMemo(() => settled().filter(code => plan().must.includes(code)));
  const others = createMemo(() => settled().filter(code => !plan().must.includes(code)));

  return <aside id="board" aria-label="我的課表">
    <header class={{some: some()}}>
      <h2><span class="seal" aria-hidden="true"><i>課</i><i>表</i></span><span>我的課表</span></h2>
      <p id="sum" hidden={!some()}><b>{credits()}</b>學分<span>{count()}</span></p>
      <div id="edit" role="group" aria-label="編輯課表">
      <button type="button" data-act="paste" onClick={() => openImport()}>匯入選課清單</button>
      <button type="button" id="copy" data-act="copy" hidden={!plan().codes.length} onClick={copy}>複製清單</button>
      <button type="button" id="export" data-act="export" title="存成 CSV，可以用 Excel 開啟，包含你的留言" hidden={!LIVE || !plan().codes.length} onClick={savePlan}>匯出 CSV</button>
      <button type="button" id="wipe" data-act="wipe" hidden={!plan().codes.length} onClick={wipe}>清空</button>
      </div>
      <button type="button" id="show" hidden={!some()} data-act="show" role="switch" aria-checked={free() ? 'false' : 'true'} onClick={() => { setFree(!free()); toTop(); }}>顯示課表</button>
    </header>
    {/* A bar for each course that counts, as wide as its credits. */}
    <div id="strip" aria-hidden="true" hidden={!some()}><For each={outcome().taken.filter(c => c.credit > 0)} keyed={c => c.code}>{c =>
        <i class={['glaze', {hue: rankOf(c().code) > 0}]} style={{...glaze(c().code), 'flex-grow': c().credit}} title={`${c().name}　${c().credit} 學分`} />}</For></div>
    <Show when={!some()}><Hint /></Show>
    <p id="freehint" role="status">{free() ? '已選的課暫時忽略：點選或拖曳任何時段，有課的也可以，搜尋結果不管衝堂。' : ''}</p>
    <Grid />
    <button type="button" class="link narrow" id="see" data-act="see" hidden={!filters.slots.length} onClick={() => setView('find')}>{`看這些時段的 ${fmt(hits().length)} 門課`}</button>
    <div id="clash" hidden={!pairs().length}><p id="clashtext" role="status">{`衝堂：${pairs().join('；')}`}</p>
      <button type="button" id="rank" data-act="rank" hidden={!unranked(plan().codes).length} onClick={rankClashing}>互為備選，排入志願序</button></div>
    <Show when={some() && planned().length < 3}><Hint /></Show>
    <div id="plan">
      <section id="wishes" hidden={!plan().wish.length}><header><h3>登記志願</h3>
        <button type="button" class="link" id="copyrank" data-act="copyrank" title="用 Firefox 外掛帶到學校的「初選登記選課」頁" onClick={copyWishes}>複製志願序</button></header><p>上面的優先，拖曳 ☰ 調整順序。時間重疊或同一門課的志願互為備選，不算衝堂。</p><Wishes /></section>
      <Offer />
      <Odds />
      <section id="required" hidden={!must().length}><details><summary><h3>必修課</h3><span id="mustn" class="num">{`${must().length} 門`}</span></summary><p>已在學校的選課清單裡，不用排志願。</p>
        <ul id="must"><For each={must()}>{code => <Line code={code} />}</For></ul></details></section>
      <section id="others" hidden={!others().length}><h3 hidden={!must().length}>其他課</h3>
        <ul id="fixed"><For each={others()}>{code => <Line code={code} extra={<button type="button" class="link" data-act="wish" data-code={code} onClick={() => toggleWish(code)}>排入志願</button>} />}</For></ul></section>
    </div>
  </aside>;
}
