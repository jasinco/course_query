import {createEffect, flush, onSettled, Show} from 'solid-js';
import {Board} from './components/Board';
import {Details} from './components/Details';
import {Find, Mark, Top} from './components/Find';
import {ImportDialog} from './components/ImportDialog';
import {Modal} from './components/parts';
import {catalog, found} from './catalog';
import {comments} from './comments';
import {framed, importFile, openImport, setFramed, syllabus} from './dialogs';
import {HEAD} from './import';
import {askOdds, askOffer, oddsKey, offerKey} from './odds';
import {plan, planned} from './plan';
import {scrollKey, smoothWheel} from './scroll';
import {activeClass, classKey, setFree} from './search';
import {className, findClass, lost, send, sendOwn, setLost} from './server';
import {stars} from './stars';
import {setView, state, store, view, type View} from './storage';
import {message, setMessage} from './toast';

/** The school's own search page, where the syllabus is. */
function SchoolSite() {
  return <Modal id="site" labelledby="sname" open={!!framed()} onClose={() => setFramed(null)}>
    <Show when={framed()}>{c => <>
      <header class="band"><h3 id="sname">{`${c().name} ${c().code}`}</h3><p>課號已填好，按「查詢」，再按表格最右邊的「⋯」（看不到就往右捲）</p>
        <a class="link" id="sout" target="_blank" rel="noopener" href={syllabus(c())}>在新分頁開啟</a><button type="button" class="link" data-act="shut" onClick={() => setFramed(null)}>關閉</button></header>
      <iframe title="臺科大課程查詢系統" sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-downloads allow-modals" src={syllabus(c())} />
    </>}</Show>
  </Modal>;
}

/** Stays until the server answers again, or until the user has read it. */
function Lost() {
  return <div id="lost" role="alert" hidden={!lost()}><Show when={lost()}>
    <span>course-query 沒有回應，請確認它還在執行。修改會先留在這個瀏覽器，恢復後自動存回。</span>
    <button type="button" data-act="read" onClick={() => setLost(false)}>知道了</button></Show></div>;
}

function Toast() {
  // A new element for every message, so that a screen reader also announces one that is the same as the last.
  return <div id="toast" role="status" hidden={!message()}><span id="tmsg"><Show when={message()} keyed>{m => <span>{m.text}</span>}</Show></span>
    <button type="button" data-act="undo" id="undo" hidden={!message()?.undo} onClick={() => { message()?.undo?.(); setMessage(null); }}>復原</button></div>;
}

function Tab(props: {view: View; text: string; count?: string}) {
  return <button type="button" data-view={props.view} aria-pressed={view() === props.view ? 'true' : 'false'} onClick={() => setView(props.view)}>{props.text}<span>{props.count}</span></button>;
}

function Planner() {
  createEffect(() => view(), v => { document.body.dataset.view = v; });
  createEffect(() => JSON.stringify(state()), store);
  createEffect(() => ({now: plan(), semester: catalog().semester}), ({now, semester}) => { send(now, semester); });
  createEffect(() => [comments.all(), stars.all()], () => { const soon = setTimeout(sendOwn, 400); return () => clearTimeout(soon); });
  // Not for every step of a quick change.
  createEffect(oddsKey, key => {
    const stop = new AbortController(), soon = setTimeout(askOdds, 120, key, stop.signal);
    return () => { clearTimeout(soon); stop.abort(); };
  });
  createEffect(offerKey, key => {
    const stop = new AbortController(), soon = setTimeout(askOffer, 120, key, stop.signal);
    return () => { clearTimeout(soon); stop.abort(); };
  });
  createEffect(() => planned().length, n => { if (!n) setFree(false); });
  createEffect(() => ({key: activeClass() ? '' : classKey(), name: className(), data: catalog()}), ({key, name}) => {
    const stop = new AbortController();
    findClass(key, name, stop.signal);
    return () => stop.abort();
  });

  onSettled(() => {
    const listeners = new AbortController(), {signal} = listeners;
    smoothWheel(signal);
    addEventListener('dragover', e => { if (e.dataTransfer?.types.includes('Files')) e.preventDefault(); }, {signal});
    addEventListener('drop', e => { const file = e.dataTransfer?.files[0]; if (file) { e.preventDefault(); importFile(file); } }, {signal});
    // Pasting the plugin's text anywhere opens the box with it, even from the search box.
    addEventListener('paste', e => {
      const text = e.clipboardData?.getData('text') ?? '';
      if ((e.target as Element).id !== 'ptext' && HEAD.test(text)) { e.preventDefault(); openImport(text); }
    }, {signal});
    /* WebKit rings whatever gets the focus from the page itself, even after a click: the first button of the popup, and the
       course that opened it. The ring is for those who go from one to the next by keyboard. */
    const by = (what: string) => { document.documentElement.dataset.by = what; };
    addEventListener('pointerdown', () => by('mouse'), {signal, capture: true});
    addEventListener('keydown', e => { if (e.key === 'Tab') by('keys'); }, {signal, capture: true});
    addEventListener('keydown', e => {
      if (!document.querySelector('dialog[open],:popover-open') && scrollKey(e)) return;
      if (e.key !== '/' || /INPUT|TEXTAREA/.test((e.target as Element).tagName) || document.querySelector('dialog[open],:popover-open')) return;
      e.preventDefault();
      setView('find');
      flush();
      // At once, because the next key may be a / as well.
      const q = document.getElementById('q') as HTMLInputElement;
      q.focus();
      q.select();
    }, {signal});
    return () => listeners.abort();
  });

  return <>
    <nav id="tabs" aria-label="檢視">
      <Tab view="find" text="找課" />
      <Tab view="board" text="我的課表" count={planned().length ? `（${planned().length}）` : ''} />
    </nav>
    <Top />
    <Find />
    <Board />
    <Details />
    <SchoolSite />
    <ImportDialog />
    <div id="notes"><Lost /><Toast /></div>
  </>;
}

export function App() {
  return <Show when={found} fallback={<><header id="top"><h1><Mark />臺科大課程查詢</h1></header>
    <main id="find"><p id="missing">找不到 courses.js。請先在這個資料夾執行 go run ../.. -download，再重新整理。</p></main></>}><Planner /></Show>;
}
