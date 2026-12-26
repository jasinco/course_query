import {render} from '@solidjs/web';
import {App} from './App';
import {found} from './catalog';
import {comments} from './comments';
import {connect} from './server';
import {stars} from './stars';
import {restore, state, type Kept} from './storage';
import './styles.css';

if (/^Linux/.test(navigator.platform)) document.documentElement.dataset.os = 'linux';

function start(kept?: Kept) {
  if (found) { restore(kept); comments.restore(); stars.restore(); }
  render(() => <App />, document.body);
  if (found) connect();
}

const hot = window.claude?.hot;
hot?.snapshot?.(() => ({S: state()}));
if (hot?.ready) hot.ready(start);
else start();
