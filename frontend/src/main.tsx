import {render} from '@solidjs/web';
import {App} from './App';
import {found} from './catalog';
import {connect} from './server';
import {restore, state, type Kept} from './storage';
import './styles.css';

function start(kept?: Kept) {
  if (found) restore(kept);
  render(() => <App />, document.body);
  if (found) connect();
}

const hot = window.claude?.hot;
hot?.snapshot?.(() => ({S: state()}));
if (hot?.ready) hot.ready(start);
else start();
