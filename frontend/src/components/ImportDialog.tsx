import {importError, importFile, importing, importText, importTyped, setImportError, setImporting, setImportText} from '../dialogs';
import {codesInText} from '../import';
import {Modal} from './parts';

export function ImportDialog() {
  let file!: HTMLInputElement;
  const listed = () => codesInText(importText());
  const found = () => {
    const {codes, kind, term} = listed();
    if (importError()) return importError();
    return codes.length ? `讀到 ${codes.length} ${kind === '志願序' ? '個志願' : '門課'}${term ? `，${term} 學期` : ''}` : importText().trim() ? '沒有讀到課號' : '';
  };
  return <Modal id="paste" labelledby="ptitle" open={importing()} onClose={() => setImporting(false)}><div class="band"><h3 id="ptitle">匯入選課清單</h3></div><div class="body">
    <p>從學校選課系統的這兩頁帶入資料，一次一頁，先後都可以：</p>
    <ul><li><b>選課清單</b>：把你的所有課程加入課表</li><li><b>初選登記選課</b>：加入登記的志願，並照學校的順序排好</li></ul>
    <p>兩頁都匯入後，只出現在選課清單的課會列為必修課，不用排志願。匯入只會加入課程，不會移除課表裡原有的課。</p>
    <section><h4 id="pone">貼上</h4>
      <p id="pwhat">在上面其中一頁按 Firefox 外掛的複製按鈕，貼到這裡，再按「匯入」。也可以自己輸入課號，一行一個。</p>
      <textarea id="ptext" rows="6" spellcheck={false} autocomplete="off" aria-labelledby="pone" aria-describedby="pwhat" value={importText()} onInput={e => { setImportError(''); setImportText(e.currentTarget.value); }} />
      <p id="pfound" role="status">{found()}</p>
      <button type="button" class="solid" id="ptake" data-act="put" disabled={!listed().codes.length} onClick={importTyped}>匯入</button></section>
    <section><h4>選擇檔案</h4>
      <p>沒有外掛的話，在上面其中一頁按 Ctrl+S 存檔，再選那個 .html 檔，或把它拖進來。選好就會直接匯入，檔案不會傳到網路上。</p>
      <button type="button" class="line" data-act="pick" onClick={() => file.click()}>選擇 .html 檔</button>
      <input ref={file} type="file" id="pick" accept=".html,.htm" hidden onChange={async () => { await importFile(file.files?.[0]); file.value = ''; }} /></section>
    <button type="button" class="link" data-act="nopaste" onClick={() => setImporting(false)}>關閉</button>
  </div></Modal>;
}
